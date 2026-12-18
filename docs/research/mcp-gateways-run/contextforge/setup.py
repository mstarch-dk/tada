"""Registers the sample servers, and one virtual server per run with the tools of that run."""
import json, time
from mcp import http, mint
G = "http://gw:4444"
A = {"Authorization": "Bearer " + mint(sub="admin@example.com", is_admin=True, teams=None, ttl=3600)}
def req(m, p, b=None):
    s, _, r = http(m, G + p, b, A)
    if s >= 300: print("setup", m, p, s, r[:400].decode())
    return json.loads(r) if r[:1] in (b"{", b"[") else r
for _ in range(90):
    if http("GET", G + "/health")[0] == 200: break
    time.sleep(1)
gws = {n: req("POST", "/gateways", {"name": n, "url": f"http://{n}:8000/mcp", "transport": "STREAMABLEHTTP", "auth_type": "bearer",
       "auth_token": f"{n}-key-canary", "visibility": "public"}).get("id") for n in ("tickets", "notes")}
tools = req("GET", "/tools?limit=0")
tools = tools if isinstance(tools, list) else tools.get("tools", tools)
ids = {t["name"]: t["id"] for t in tools}
print("setup tools", sorted(ids))
runs = {"run-a": ["tickets-read-ticket", "tickets-big-output", "notes-search-notes", "notes-injected-note"],
        "run-b": ["notes-search-notes"], "run-c": []}
out = {r: req("POST", "/servers", {"server": {"name": r, "associated_tools": [ids[t] for t in ts if t in ids]},
       "visibility": "public"}).get("id") for r, ts in runs.items()}
role = req("POST", "/rbac/roles", {"name": "runner", "description": "call tools", "scope": "global",
                                   "permissions": ["tools.read", "tools.execute", "servers.use", "servers.read"]}).get("id")
for r in [*runs, "run-p"]:
    req("POST", "/auth/email/admin/users", {"email": f"{r}@example.com", "password": "Canary-Passw0rd-Run!", "full_name": r, "is_admin": False})
    req("POST", f"/rbac/users/{r}@example.com/roles", {"role_id": role, "scope": "global"})
json.dump({"servers": out, "gateways": gws}, open("/state/state.json", "w"))
print("setup servers", out)
