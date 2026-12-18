import json
from mcp import http, mint
jwt = True
names = {t: t.replace("/", "-").replace("_", "-") for t in ("tickets/read_ticket", "tickets/delete_ticket", "tickets/big_output",
                                                            "notes/search_notes", "notes/injected_note")}
state = json.load(open("/state/state.json"))
def url(run): return f"http://gw:4444/servers/{state['servers'][run]}/mcp"
def token(run, tools, **kw):
    # The tools come from the virtual server; the token is bound to that server.
    srv = "run-a" if run == "run-p" else run
    return mint(sub=run + "@example.com", teams=[], run=run, scopes={"server_id": state["servers"][srv],
                "permissions": ["tools.read", "tools.execute", "servers.use"]}, **kw)
def refresh():
    h = {"Authorization": "Bearer " + mint(sub="admin@example.com", is_admin=True, teams=None)}
    return [http("POST", f"http://gw:4444/gateways/{g}/tools/refresh", {}, h)[2].decode()[:200] for g in state["gateways"].values()]
