"""Small MCP client and token minting, standard library plus cryptography."""
import base64, json, os, sys, time, urllib.error, urllib.request
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import padding, rsa

ISSUER = "http://issuer:8000"


def b64(b): return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def keys(out="/keys"):
    for name in ("issuer", "stranger"):
        k = rsa.generate_private_key(public_exponent=65537, key_size=2048)
        open(f"{out}/{name}.pem", "wb").write(k.private_bytes(
            serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()))
        open(f"{out}/{name}.pub", "wb").write(k.public_key().public_bytes(
            serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo))
        if name == "issuer":
            n = k.public_key().public_numbers()
            num = lambda i: b64(i.to_bytes((i.bit_length() + 7) // 8, "big"))
            json.dump({"keys": [{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1", "n": num(n.n), "e": num(n.e)}]},
                      open(f"{out}/jwks.json", "w"))
    for f in os.listdir(out):
        os.chmod(f"{out}/{f}", 0o644)


def mint(key="issuer", ttl=600, **claims):
    now = int(time.time())
    body = {"iss": ISSUER, "aud": "mcp-gateway", "iat": now, "exp": now + ttl, "jti": os.urandom(8).hex(), **claims}
    head = {"alg": "RS256", "typ": "JWT", "kid": "k1"}
    msg = b64(json.dumps(head).encode()) + "." + b64(json.dumps(body).encode())
    k = serialization.load_pem_private_key(open(f"/keys/{key}.pem", "rb").read(), None)
    return msg + "." + b64(k.sign(msg.encode(), padding.PKCS1v15(), hashes.SHA256()))


def http(method, url, body=None, headers=None, timeout=60):
    data = None if body is None else json.dumps(body).encode()
    r = urllib.request.Request(url, data, {"Content-Type": "application/json", **(headers or {})}, method=method)
    try:
        with urllib.request.urlopen(r, timeout=timeout) as resp:
            return resp.status, dict(resp.headers), resp.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except Exception as e:
        return 0, {}, repr(e).encode()


class Session:
    def __init__(self, url, token=None, sid=None):
        self.url, self.token, self.sid, self.n = url, token, sid, 0

    def rpc(self, method, params=None, notify=False):
        h = {"Accept": "application/json, text/event-stream", "MCP-Protocol-Version": "2025-06-18"}
        if self.token:
            h["Authorization"] = "Bearer " + self.token
        if self.sid:
            h["Mcp-Session-Id"] = self.sid
        self.n += 1
        msg = {"jsonrpc": "2.0", "method": method, "params": params or {}}
        if not notify:
            msg["id"] = self.n
        status, headers, raw = http("POST", self.url, msg, h)
        for k, v in headers.items():
            if k.lower() == "mcp-session-id":
                self.sid = v
        text = raw.decode(errors="replace")
        for line in text.splitlines():
            if line.startswith("data:") and '"id"' in line:
                text = line[5:].strip()
        try:
            return status, json.loads(text)
        except ValueError:
            return status, text

    def open(self):
        r = self.rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                    "clientInfo": {"name": "probe", "version": "1"}})
        if r[0] == 200:
            self.rpc("notifications/initialized", notify=True)
        return r

    def tools(self):
        s, r = self.rpc("tools/list")
        if isinstance(r, dict) and "result" in r:
            return sorted(t["name"] for t in r["result"]["tools"]), r["result"]["tools"]
        return short(s, r), []

    def call(self, name, **args):
        return short(*self.rpc("tools/call", {"name": name, "arguments": args}))


def short(status, r):
    """One readable line: HTTP status, and the result or error, cut to 160 characters."""
    if isinstance(r, dict) and "result" in r:
        res = r["result"]
        text = "".join(c.get("text", "") for c in res.get("content", [])) if "content" in res else json.dumps(res)
        kind = "TOOL-ERROR" if res.get("isError") else "OK"
        return f"{status} {kind} [{len(text)} chars] {text[:160]}"
    text = json.dumps(r) if not isinstance(r, str) else r
    return f"{status} REFUSED {text[:160]}"


if __name__ == "__main__" and sys.argv[1:] == ["keys"]:
    keys()
