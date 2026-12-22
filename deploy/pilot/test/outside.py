"""Stands in for the internet in the test: takes the heartbeat and the mail of
Alertmanager, and writes down that they came. Below /repos/ it is GitHub for
the check of the protected paths: it keeps rulesets and CODEOWNERS as GitHub
does, and shows who has an exception only to a caller with a token."""
import datetime
import http.server
import json
import re
import socketserver
import threading


def log(text):
    print(text, flush=True)


rulesets = {}  # by number
codeowners = {}  # by repository
RULESET = re.compile(r"^/repos/([^/]+/[^/]+)/rulesets(?:/(\d+))?$")
CODEOWNERS = re.compile(r"^/repos/([^/]+/[^/]+)/contents/\.github/CODEOWNERS$")


class Heartbeat(http.server.BaseHTTPRequestHandler):
    def answer(self, status, body=None):
        text = b"" if body is None else json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(text)))
        self.end_headers()
        self.wfile.write(text)

    def github(self):
        text = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        body = json.loads(text) if text else {}
        path = self.path.split("?")[0]
        if self.command != "GET" and not self.headers.get("Authorization"):
            return self.answer(401, {"message": "Requires authentication"})
        if m := CODEOWNERS.match(path):
            if self.command == "PUT":
                codeowners[m[1]] = body["content"]
                return self.answer(200, {})
            if m[1] not in codeowners:
                return self.answer(404, {"message": "Not Found"})
            return self.answer(200, {"content": codeowners[m[1]] + "\n"})
        m = RULESET.match(path)
        if not m:
            return self.answer(404, {"message": "Not Found"})
        repository, number = m[1], int(m[2] or 0)
        if number and number not in rulesets:
            return self.answer(404, {"message": "Not Found"})
        if self.command in ("POST", "PUT"):
            number = number or max(rulesets, default=0) + 1
            body.update(id=number, repository=repository, updated_at=datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"))
            rulesets[number] = body
            return self.answer(200, body)
        if self.command == "DELETE":
            del rulesets[number]
            return self.answer(204)
        if not number:
            return self.answer(200, [{"id": n, "name": r["name"]} for n, r in rulesets.items() if r["repository"] == repository])
        shown = {k: v for k, v in rulesets[number].items() if k != "repository"}
        if not self.headers.get("Authorization"):
            shown.pop("bypass_actors", None)
        return self.answer(200, shown)

    def do_GET(self):
        self.github()

    def do_PUT(self):
        self.github()

    def do_DELETE(self):
        self.github()

    def do_POST(self):
        if self.path.startswith("/repos/"):
            return self.github()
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
