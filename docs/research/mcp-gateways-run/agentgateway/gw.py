from mcp import mint
jwt = True
names = {t: t.replace("/", "_") for t in ("tickets/read_ticket", "tickets/delete_ticket", "tickets/big_output",
                                          "notes/search_notes", "notes/injected_note")}
def url(run): return "http://gw:3000/mcp"
def token(run, tools, **kw): return mint(sub=run, run=run, tools=tools, **kw)
