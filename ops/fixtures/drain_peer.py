"""Synthetic loopback-only peers; no real provider credentials or traffic."""
import http.server, threading, pathlib, json, urllib.request, time, os
R=pathlib.Path('/fixture'); lock=threading.Lock(); counts={}; active_podcast=0
def mark(name, obj):
    with lock:
        counts[name]=counts.get(name,0)+1
        (R/(name+'.json')).write_text(json.dumps({'count':counts[name],**obj}))
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self,*a): pass
    def do_GET(self):
        with lock: busy=active_podcast>0
        self.send_response(503 if busy else 200); self.end_headers(); self.wfile.write(json.dumps({'version':1,'ready':not busy,'capacity':0 if busy else 1}).encode())
    def do_POST(self):
        global active_podcast
        self.rfile.read(int(self.headers.get('Content-Length','0')))
        kind='tts' if self.path=='/audio/speech' else 'podcast'
        if kind=='podcast':
            with lock: active_podcast+=1
        mark(kind,{'entered':True,'resume_offset':self.headers.get('X-Resume-Offset')})
        # A control file, not elapsed time, permits the synthetic operation to finish.
        while not (R/('release-'+kind)).exists(): time.sleep(.02)
        try:
            if kind=='tts':
                self.send_response(200); self.end_headers(); self.wfile.write(b'synthetic-audio')
            else:
                self.send_response(503); self.end_headers()
        except (BrokenPipeError,ConnectionResetError): pass
        if kind=='podcast':
            with lock: active_podcast-=1
        mark(kind+'-completed',{'completed':True})
threading.Thread(target=http.server.ThreadingHTTPServer(('127.0.0.1',9898),H).serve_forever,daemon=True).start()
(R/'fixture-ready').touch()
while not (R/'start-tts').exists(): time.sleep(.02)
def request():
    req=urllib.request.Request('http://127.0.0.1:8787/tts',data=b'{"text":"synthetic drain request"}',headers={'Authorization':'Bearer fixture-only','Content-Type':'application/json'})
    try:
        with urllib.request.urlopen(req,timeout=120) as response: mark('tts-client',{'status':response.status,'bytes':len(response.read())})
    except Exception as e: mark('tts-client',{'error':type(e).__name__})
threading.Thread(target=request,daemon=True).start()
while not (R/os.environ.get('FINISH_FILE','finish-fixture')).exists(): time.sleep(.02)
