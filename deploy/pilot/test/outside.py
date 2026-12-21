"""Stands in for the internet in the test: takes the heartbeat and the mail of
Alertmanager, and writes down that they came."""
import http.server
import socketserver
import threading


def log(text):
    print(text, flush=True)


class Heartbeat(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        log("heartbeat")
        self.send_response(200)
        self.end_headers()

    def log_message(self, *args):
        pass


class Mail(socketserver.StreamRequestHandler):
    """As far as STARTTLS: the certificate would not be valid."""

    def handle(self):
        self.wfile.write(b"220 test\r\n")
        for line in self.rfile:
            command = line.strip().upper()
            if command.startswith(b"EHLO"):
                self.wfile.write(b"250-test\r\n250 STARTTLS\r\n")
            elif command == b"STARTTLS":
                log("mail")
                return


threading.Thread(target=socketserver.ThreadingTCPServer(("", 587), Mail).serve_forever, daemon=True).start()
http.server.ThreadingHTTPServer(("", 443), Heartbeat).serve_forever()
