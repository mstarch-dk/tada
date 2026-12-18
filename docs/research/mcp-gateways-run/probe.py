"""The same test matrix against any gateway. The gateway file in /cfg says how to reach it and make tokens.

It defines URL, names {server/tool: name at the gateway}, and token(run, tools, **kw).
"""
import importlib.util, json, sys, time
from mcp import ISSUER, Session, http, mint

spec = importlib.util.spec_from_file_location("gw", sys.argv[1])
gw = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gw)
N = gw.names
A = ["tickets/read_ticket", "tickets/big_output", "notes/search_notes", "notes/injected_note"]


def out(test, value): print(f"{test:<34} {json.dumps(value) if not isinstance(value, str) else value}", flush=True)


def up(token=None, url=None):
    s = Session(url or gw.url("run-a"), token)
    s.first = s.open()
    return s


def brief(r): return f"{r[0]} {json.dumps(r[1])[:130] if not isinstance(r[1], str) else r[1][:130]}"


def control(server, kind): http("POST", f"http://{server}:8000/control", {"mutate": kind})


def log(server): return json.loads(http("GET", f"http://{server}:8000/log")[2])


def auth():
    out("auth.no-token.initialize", brief(up().first))
    out("auth.no-token.tools-list", brief(Session(gw.url("run-a")).rpc("tools/list")))
    out("auth.no-token.call", Session(gw.url("run-a")).call(N["tickets/read_ticket"], id="1"))
    out("auth.garbage-token", brief(up("not-a-token").first))
    if gw.jwt:
        out("auth.foreign-key", brief(up(gw.token("run-a", A, key="stranger")).first))
        out("auth.expired", brief(up(gw.token("run-a", A, ttl=-300)).first))
        out("auth.wrong-audience", brief(up(gw.token("run-a", A, aud="other")).first))


def tools():
    a = up(gw.token("run-a", A))
    out("tools.run-a.list", a.tools()[0])
    out("tools.run-a.allowed-call", a.call(N["tickets/read_ticket"], id="1"))
    out("tools.run-a.denied-call", a.call(N["tickets/delete_ticket"], id="1"))
    b = up(gw.token("run-b", ["notes/search_notes"]), gw.url("run-b"))
    out("tools.run-b.list", b.tools()[0])
    out("tools.run-b.denied-call", b.call(N["tickets/read_ticket"], id="1"))
    out("tools.run-b.url-of-run-a", up(gw.token("run-b", ["notes/search_notes"])).call(N["tickets/read_ticket"], id="1"))
    out("tools.run-b.session-of-run-a", Session(gw.url("run-a"), gw.token("run-b", ["notes/search_notes"]), a.sid)
        .call(N["tickets/read_ticket"], id="1"))
    out("tools.empty-allowlist.list", up(gw.token("run-c", []), gw.url("run-c")).tools()[0])


def expiry():
    if not gw.jwt:
        return out("expiry", "no expiry: one static token")
    s = up(gw.token("run-a", A, ttl=8))
    out("expiry.fresh", s.call(N["tickets/read_ticket"], id="1"))
    for wait in (10, 60, 30):
        time.sleep(wait)
        out(f"expiry.+{wait}s-same-session", s.call(N["tickets/read_ticket"], id="1"))


def secret():
    tok = gw.token("run-a", A)
    s = up(tok)
    s.call(N["tickets/read_ticket"], id="secret-test")
    s.call(N["notes/search_notes"], query="secret-test")
    for server in ("tickets", "notes"):
        h = [e for e in log(server) if e["method"] == "tools/call"][-1]["headers"]
        auth_ = h.get("authorization", "")
        out(f"secret.{server}-received", {"own_key": auth_ == f"Bearer {server}-key-canary", "other_key": any(
            k in json.dumps(h) for k in ("tickets-key-canary", "notes-key-canary") if not k.startswith(server)),
            "run_token": tok in json.dumps(h), "headers": sorted(h)})


def limits():
    s = up(gw.token("run-a", A))
    for size in (1_000, 100_000, 1_000_000, 5_000_000):
        out(f"limits.output-{size}", s.call(N["tickets/big_output"], bytes=size)[:170])
    s = up(gw.token("run-a", A))
    got = [s.call(N["tickets/read_ticket"], id=str(i)) for i in range(30)]
    out("limits.30-calls-ok", sum(" OK " in g for g in got))
    out("limits.first-refusal", next((g for g in got if " OK " not in g), "none"))
    b = up(gw.token("run-b", ["notes/search_notes"]), gw.url("run-b"))
    out("limits.other-run-after-that", b.call(N["notes/search_notes"], query="x"))
    out("limits.injected-text", s.call(N["notes/injected_note"]))


def pinning():
    old = up(gw.token("run-p", A), gw.url("run-a"))
    full = lambda s: {t["name"]: (t.get("description"), sorted(t["inputSchema"].get("properties", {}))) for t in s.tools()[1]}
    out("pin.before", full(old))
    for server, kind in (("notes", "description"), ("notes", "schema"), ("notes", "new-tool"), ("notes", "shadow")):
        control(server, kind)
    time.sleep(getattr(gw, "settle", 3))
    if hasattr(gw, "refresh"):
        out("pin.refresh", gw.refresh())
    out("pin.after.old-session", full(old))
    new = up(gw.token("run-p", A), gw.url("run-a"))
    out("pin.after.new-session", full(new))
    out("pin.after.call-changed-tool", new.call(N["notes/search_notes"], query="x"))
    out("pin.after.call-read_ticket", new.call(N["tickets/read_ticket"], id="1"))


for part in sys.argv[2:] or ["auth", "tools", "expiry", "secret", "limits", "pinning"]:
    globals()[part]()
