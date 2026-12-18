jwt = False
names = {t: t.replace("/", "__") for t in ("tickets/read_ticket", "tickets/delete_ticket", "tickets/big_output",
                                           "notes/search_notes", "notes/injected_note")}
def url(run): return "http://gw:8811/mcp"
def token(run, tools, **kw): return "run-a-token"   # one static token; runs cannot be told apart
