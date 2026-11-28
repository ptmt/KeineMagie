"""Loopback-only synthetic Dictation CRUD fixture; never calls providers."""
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

state = {}
release = threading.Event()
release.set()

def reset():
    release.set()
    state.update(items=[dict(id=f"swipe-{i}", title="Synthetic duplicate" if i > 1 else "Synthetic draft", language="de", created=f"2026-11-2{i}", mode="whole", step=0, replays=0, draft=f"Preserved draft {i}", revision=1, checked=i > 1, assisted=False, plan=[], ready=[]) for i in range(1, 4)], requests=[], fail=False)

reset()

class Handler(BaseHTTPRequestHandler):
    def reply(self, value, code=200):
        body = json.dumps(value).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        if self.path == "/reset":
            reset()
        elif self.path == "/fail":
            state["fail"] = True
        elif self.path == "/unauthorized":
            state["fail"] = "unauthorized"
        elif self.path == "/offline":
            state["fail"] = "offline"
        elif self.path == "/hold":
            release.clear()
        elif self.path == "/release":
            release.set()
        elif self.path == "/recover":
            state["fail"] = False
        self.reply(state)

    def do_GET(self):
        if self.path == "/state":
            return self.reply(state)
        state["requests"].append(["GET", self.path])
        if self.path == "/v1/learning/dictations":
            return self.reply(dict(items=state["items"], tts_available=False, languages=["de"]))
        item = next((x for x in state["items"] if self.path.endswith("/" + x["id"])), None)
        self.reply(item or {}, 200 if item else 404)

    def do_DELETE(self):
        state["requests"].append(["DELETE", self.path, self.headers.get("X-Expected-Owner")])
        release.wait(45)
        if state["fail"] == "offline":
            self.connection.close()
            self.close_connection = True
            return
        if state["fail"] == "unauthorized":
            return self.reply({}, 401)
        if state["fail"]:
            return self.reply({}, 503)
        item = next((x for x in state["items"] if self.path.split("?")[0].endswith("/" + x["id"])), None)
        if item:
            state["items"].remove(item)
        self.reply({}, 200 if item else 404)

if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", 18884), Handler).serve_forever()
