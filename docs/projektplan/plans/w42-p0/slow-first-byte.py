# File server that acts like a pull-through cache on a miss (W-42 P0, "A late first byte"): every request for a file waits until
# DELAY seconds after the first request for that file. Usage: slow-first-byte.py <seconds> <content directory> <log file>.
# A file lies at <content directory>/<last two digits>/<SHA-1>/<SHA-1>, in capitals. The address is a placeholder; the paths were fixed in the run.
import http.server,os,re,time,threading,sys
DELAY=float(sys.argv[1]); first={}; lock=threading.Lock(); log=open(sys.argv[3],"a",buffering=1)
class H(http.server.BaseHTTPRequestHandler):
    protocol_version="HTTP/1.1"
    def do_GET(s):
        h=s.path.rsplit("/",1)[1].upper(); p=f"{sys.argv[2]}/{h[-2:]}/{h}/{h}"; came=time.time()
        if not re.fullmatch("[0-9A-F]{40}",h) or not os.path.exists(p): s.send_error(404); return
        with lock: f=first.setdefault(h,came)
        time.sleep(max(0,f+DELAY-came)); n=os.path.getsize(p); m=re.match(r"bytes=(\d+)-(\d*)",s.headers.get("Range","")); a,b=(int(m[1]),min(n-1,int(m[2] or n-1))) if m else (0,n-1)
        s.send_response(206 if m else 200); s.send_header("Content-Length",str(b-a+1)); s.send_header("Accept-Ranges","bytes"); s.send_header("Content-Type","application/octet-stream")
        if m: s.send_header("Content-Range",f"bytes {a}-{b}/{n}")
        s.end_headers()
        ok="sent"
        try:
            with open(p,"rb") as x: x.seek(a); s.wfile.write(x.read(b-a+1))
        except OSError as e: ok="client gone"; s.close_connection=True
        log.write(f"{time.strftime('%H:%M:%S',time.localtime(came))} {time.strftime('%H:%M:%S')} {s.client_address[0]} {h[:12]} {a}-{b} {ok}\n")
    def log_message(*a): pass
http.server.ThreadingHTTPServer(("192.0.2.1",8531),H).serve_forever()
