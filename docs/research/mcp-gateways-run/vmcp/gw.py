from mcp import mint
jwt = True
names = {t: t.replace("/", "_") for t in ("tickets/read_ticket", "tickets/delete_ticket", "tickets/big_output",
                                          "notes/search_notes", "notes/injected_note")}
def url(run): return "http://gw:4483/mcp"
def token(run, tools, **kw): return mint(sub=run, run=run, tools=[names[t] for t in tools], **kw)
