import http.server, time, socketserver
class H(http.server.SimpleHTTPRequestHandler):
    def do_GET(self):
        if self.path == '/slowfinish':
            time.sleep(15)
            self.send_response(200); self.end_headers(); self.wfile.write(b'//done')
            return
        super().do_GET()
class S(socketserver.TCPServer): allow_reuse_address = True
S(('127.0.0.1', 8385), H).serve_forever()
