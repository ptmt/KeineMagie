"""Native browser HTTP phases against shipped modules; disposable synthetic APIs.

No fetch replacement, live origin, stored browser profile, or provider traffic.
HOLD_MS is fixture stimulus, never an application deadline. Outputs contain only
fixture paths/timings and UI states. Run in an environment permitting browsers.
"""
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Event, Thread
from urllib.parse import urlsplit
import json
import os
import tempfile

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
OUT = Path(os.environ.get("EVIDENCE_DIR", str(Path(tempfile.gettempdir()) / "km-session-transport")))
HOLD_MS = int(os.environ.get("HOLD_MS", "1200"))
PATHS = {"session": "/v1/web/session", "config": "/v1/web/config",
         "provider": "/v1/provider", "history": "/v1/translations",
         "jobs": "/v1/podcasts", "feeds": "/v1/podcasts/subscriptions"}
PAYLOADS = {"session": {"user": {"id": "fixture-owner"}, "csrf_token": "fixture-csrf"},
            "config": {"apple_available": False, "pairing_available": True},
            "provider": {"connected": True, "status": "connected", "selected_model": "fixture"},
            "history": {"items": []}, "jobs": {"items": [], "worker_available": True},
            "feeds": {"items": [{"id": "Feed_A", "title": "Synthetic private podcast", "episodes": []}]}}


class Case:
    def __init__(self, target, phase):
        self.target, self.phase = target, phase
        self.identity = Event()
        self.release = Event()
        self.reached = Event()


class Handler(SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(ROOT), **kwargs)

    def log_message(self, *args):
        pass

    def do_POST(self):
        self.send_error(405, "Synthetic fixture is GET-only")

    def do_GET(self):
        path = urlsplit(self.path).path
        if not path.startswith("/v1/"):
            return super().do_GET()
        case = self.server.case
        key = next((k for k, v in PATHS.items() if v == path), None)
        value = PAYLOADS.get(key, {"items": []})
        body = json.dumps(value).encode()
        # Identity is always explicitly admitted after the cold privacy assertion.
        if key == "session" and not case.identity.wait(15):
            return
        try:
            if key == case.target and case.phase == "headers":
                case.reached.set()
                if not case.release.wait(15):
                    return
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            # Flush actual headers plus a partial JSON body; response.json()
            # must remain pending until the remaining bytes arrive over HTTP.
            self.wfile.write(body[:1])
            self.wfile.flush()
            if key == case.target and case.phase == "body":
                case.reached.set()
                if not case.release.wait(15):
                    return
            self.wfile.write(body[1:])
        except (BrokenPipeError, ConnectionResetError):
            pass


results = []
server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
origin = f"http://127.0.0.1:{server.server_port}"
try:
    with sync_playwright() as p:
        for engine in os.environ.get("BROWSERS", "chromium,webkit").split(","):
            browser = getattr(p, engine).launch()
            try:
                for target in PATHS:
                    for phase in ("headers", "body"):
                        case = server.case = Case(target, phase)
                        context = browser.new_context(locale="de-DE")
                        page = context.new_page()
                        errors = []
                        calls = []
                        page.on("pageerror", lambda e: errors.append(str(e)))

                        def guard(route):
                            request = route.request
                            assert request.url.startswith(origin + "/"), "No external fixture traffic"
                            assert request.method == "GET", "No mutating/paid requests"
                            if "/v1/" in request.url:
                                calls.append(urlsplit(request.url).path)
                            route.continue_()

                        page.route("**/*", guard)
                        page.add_init_script("""window.latency=[];
                          document.addEventListener('DOMContentLoaded',()=>{
                            const root=document.documentElement;
                            const sample=()=>{const text=root.hasAttribute('data-checking')?'checking':'released';
                              if(window.latency.at(-1)?.text!==text)window.latency.push({ms:performance.now(),text});};
                            new MutationObserver(sample).observe(root,{attributes:true,attributeFilter:['data-checking']});sample();
                          });""")
                        try:
                            page.goto(origin + "/#podcasts")
                            page.wait_for_function("() => window.latency?.[0]?.text === 'checking'")
                            assert not page.locator("#podcast-content").inner_text()
                            assert not any(path in calls for path in (PATHS["feeds"], PATHS["jobs"], PATHS["history"], PATHS["provider"]))
                            case.identity.set()
                            if target == "provider":
                                # Profile is intentionally hidden until identity
                                # is known; use the actual visible control.
                                page.locator("#account").click()
                            page.wait_for_function("() => true")
                            # Pump the browser/event loop until the server reaches
                            # the exact selected transport phase.
                            for _ in range(100):
                                if case.reached.is_set():
                                    break
                                page.wait_for_timeout(20)
                            assert case.reached.is_set(), (target, phase, calls)
                            hold_start = page.evaluate("performance.now()")
                            page.wait_for_timeout(HOLD_MS)
                            notice_while_held = page.locator("#podcast-notice").text_content()
                            checking_while_held = page.evaluate("document.documentElement.hasAttribute('data-checking')")
                            assert not notice_while_held, "Pending reads show no loading copy"
                            if target == "session":
                                assert checking_while_held
                                assert not page.locator("#podcast-content").inner_text()
                                assert PATHS["feeds"] not in calls and PATHS["jobs"] not in calls
                            else:
                                assert not checking_while_held
                                if target not in ("feeds", "jobs"):
                                    assert "Synthetic private podcast" in page.locator("#podcast-content").inner_text()
                            release_ms = page.evaluate("performance.now()")
                            case.release.set()
                            page.wait_for_function("() => document.querySelector('#podcast-content').textContent.includes('Synthetic private podcast')")
                            resources = page.evaluate("performance.getEntriesByType('resource').filter(r=>r.name.includes('/v1/')).map(r=>({path:new URL(r.name).pathname,start:r.startTime,headers:r.responseStart,end:r.responseEnd}))")
                            trace = page.evaluate("window.latency")
                            session = next(r for r in resources if r["path"] == "/v1/web/session")
                            checking_release = next(s["ms"] for s in trace if s["text"] == "released")
                            assert checking_release >= session["end"], "Identity body must precede checking release"
                            if target != "session":
                                assert checking_release < release_ms, "Optional readiness cannot gate identity"
                            results.append({"engine": engine, "target": target, "phase": phase,
                                            "fixture_hold_ms": release_ms - hold_start,
                                            "release_ms": release_ms, "checking_release_ms": checking_release,
                                            "after_identity_body_ms": checking_release - session["end"],
                                            "notice_while_held": notice_while_held,
                                            "resources": resources, "trace": trace, "errors": errors})
                            assert not errors, errors
                            OUT.mkdir(parents=True, exist_ok=True)
                            (OUT / "transport-phases.json").write_text(json.dumps(results, indent=2))
                            print(json.dumps(results[-1]))
                        finally:
                            case.identity.set()
                            case.release.set()
                            context.close()
            finally:
                browser.close()
finally:
    server.shutdown()
    server.server_close()
