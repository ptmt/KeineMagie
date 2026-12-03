"""Hold optional module transport past the session budget, before app evaluation.

Actual shipped module graph in fresh browser contexts; loopback synthetic API
only. This regression must fail on the original static-import graph. Outputs are
synthetic timings/state, never real owner data. Scratch defaults to TMPDIR.
"""
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import urlsplit
import json
import os
import tempfile

from playwright.sync_api import sync_playwright

ROOT = Path(os.environ.get("ASSET_ROOT", Path(__file__).resolve().parents[1]))
OUT = Path(os.environ.get("EVIDENCE_DIR", str(Path(tempfile.gettempdir()) / "km-session-static")))
HOLD_MS = 8500


class Handler(SimpleHTTPRequestHandler):
    def __init__(self, *a, **kw):
        super().__init__(*a, directory=str(ROOT), **kw)

    def log_message(self, *a):
        pass


results = []
blocked = []
failures = []
server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
origin = f"http://127.0.0.1:{server.server_port}"
try:
    with sync_playwright() as p:
        for engine in os.environ.get("BROWSERS", "chromium,webkit").split(","):
            browser = getattr(p, engine).launch()
            try:
                for module, section in (("dictation-cache.mjs", "dictation"), ("coach-spoken.mjs", "coach")):
                    context = browser.new_context(locale="de-DE")
                    page = context.new_page()
                    held, calls, errors, browser_local = [], [], [], []
                    identity = {"owner": "synthetic-owner-a"}
                    page.on("pageerror", lambda e: errors.append(str(e)))

                    def route(request_route):
                        request = request_route.request
                        assert request.method == "GET", "No mutations/inference in this fixture"
                        parts = urlsplit(request.url)
                        # WebKit exposes browser-local blob requests to routing.
                        # Continuing these reads grants no network origin access;
                        # any HTTP subrequest still passes the loopback guard.
                        if parts.scheme in ("data", "blob"):
                            browser_local.append({"scheme": parts.scheme, "hostname": parts.hostname,
                                                  "path": "[browser-local payload omitted]"})
                            request_route.continue_()
                            return
                        if not request.url.startswith(origin + "/"):
                            # Browser-local URL paths can contain inline payloads
                            # or opaque IDs; never print those, queries or auth.
                            safe = {"scheme": parts.scheme, "hostname": parts.hostname,
                                    "path": "[browser-local payload omitted]" if parts.scheme in ("data", "blob") else parts.path}
                            blocked.append(safe)
                            OUT.mkdir(parents=True, exist_ok=True)
                            (OUT / "guard-blocks.json").write_text(json.dumps(blocked, indent=2))
                            print(json.dumps({"blocked_request": safe}), flush=True)
                            request_route.abort("blockedbyclient")
                            raise AssertionError("No external fixture traffic: " + json.dumps(safe))
                        path = urlsplit(request.url).path
                        if path == "/" + module:
                            held.append(request_route)
                        elif path.startswith("/v1/"):
                            calls.append(path)
                            owner = identity["owner"]
                            status, value = 200, {"items": []}
                            if path == "/v1/web/config":
                                value = {"apple_available": False, "pairing_available": True}
                            elif path == "/v1/web/session":
                                status = 200 if owner else 401
                                value = {"user": {"id": owner}, "csrf_token": "fixture-csrf"} if owner else {}
                            elif path == "/v1/podcasts/subscriptions":
                                value = {"items": [{"id": "Feed_A", "title": "Synthetic private podcast", "episodes": []}]}
                            elif path == "/v1/podcasts":
                                value = {"items": [], "worker_available": True}
                            request_route.fulfill(status=status, content_type="application/json", body=json.dumps(value))
                        else:
                            request_route.continue_()

                    page.route("**/*", route)
                    page.add_init_script("""window.sessionTrace=[];
                      const fetchOriginal=window.fetch.bind(window);
                      window.fetch=(...args)=>{window.sessionTrace.push({path:String(args[0]),ms:performance.now()});return fetchOriginal(...args);};""")
                    try:
                        # DOMContentLoaded itself waits for module evaluation on
                        # baseline, so observe from navigation commit instead.
                        page.goto(origin + "/#podcasts", wait_until="commit")
                        page.wait_for_timeout(HOLD_MS)
                        sample = {"engine": engine, "module": module,
                                  "sample_ms": page.evaluate("performance.now()"),
                                  "held_requests": len(held),
                                  "session_requests": calls.count("/v1/web/session"),
                                  "notice": page.locator("#podcast-notice").text_content(),
                                  "calls": list(calls), "trace": page.evaluate("window.sessionTrace"),
                                  "errors": list(errors)}
                        results.append(sample)
                        OUT.mkdir(parents=True, exist_ok=True)
                        (OUT / "static-module-phases.json").write_text(json.dumps(results, indent=2))
                        print(json.dumps(sample), flush=True)
                        if sample["session_requests"] != 1 or "Sitzung wird geprüft" in sample["notice"]:
                            failures.append(f"{engine}/{module}: optional static module blocked identity before restore deadline")
                            continue
                        assert not held, "Cold Podcasts must not load optional Coach/Dictation graph"
                        assert "Synthetic private podcast" in page.locator("#podcast-content").inner_text()
                        # Start optional loading, then replace identity twice and
                        # leave its route before import completion. Never replay
                        # the owner captured when the import was started.
                        page.evaluate("location.hash=" + json.dumps("#" + section))
                        for _ in range(100):
                            if held:
                                break
                            page.wait_for_timeout(20)
                        assert held, "Visiting the optional section must start its actual module graph"
                        identity["owner"] = "synthetic-owner-b"
                        page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
                        page.wait_for_function("() => window.sessionTrace.filter(r=>r.path==='/v1/web/session').length===2")
                        page.wait_for_timeout(100)
                        identity["owner"] = None
                        page.evaluate("location.hash='#podcasts';window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
                        page.wait_for_function("() => !document.querySelector('#podcast-content').textContent && document.querySelector('#podcast-add').disabled")
                        for pending in held:
                            pending.continue_()
                        held.clear()
                        page.wait_for_timeout(300)
                        page.evaluate("location.hash=" + json.dumps("#" + section))
                        selector = ".dictation-library" if section == "dictation" else ".coach-messages"
                        page.locator(selector).wait_for(state="attached")
                        assert not any(path in calls for path in ("/v1/learning/coach", "/v1/learning/dictations")), "Revoked owner must not be replayed into late mount"
                        assert not errors, errors
                        sample["late_mount_after_owner_change_and_401"] = "passed"
                        sample["browser_local_requests"] = list(browser_local)
                        sample["errors"] = list(errors)
                        (OUT / "static-module-phases.json").write_text(json.dumps(results, indent=2))
                    finally:
                        for pending in held:
                            pending.continue_()
                        context.close()
            finally:
                browser.close()
finally:
    server.shutdown()
    server.server_close()
assert not failures, failures
