"""The token of run-b (one tool) against the gateway's other ways in."""
import sys; sys.path.insert(0, "/cfg")
import gw
from mcp import Session, http
t = gw.token("run-b", []); h = {"Authorization": "Bearer " + t}
s = Session("http://gw:4444/mcp", t); print("global /mcp", s.open()[0], str(s.tools()[0])[:200], "|", s.call("tickets-read-ticket", id="1"))
b = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "tickets-read-ticket", "arguments": {"id": "1"}}}
for m, p, d in (("POST", "/rpc", b), ("POST", "/", b), ("GET", "/tools", None), ("GET", "/gateways", None), ("GET", "/servers", None),
                ("POST", "/tokens", {"name": "x"}), ("GET", "/openapi.json", None)):
    r = http(m, "http://gw:4444" + p, d, h); print(m, p, r[0], r[2][:160].decode())
no = Session("http://gw:4444/mcp"); print("no token, /health", http("GET", "http://gw:4444/health")[2][:200].decode())
