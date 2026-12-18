"""After a change: how long until clients see it? Usage: wait.py gw.py"""
import sys, time, importlib.util
from mcp import Session, http
spec = importlib.util.spec_from_file_location("gw", sys.argv[1]); gw = importlib.util.module_from_spec(spec); spec.loader.exec_module(gw)
def see():
    s = Session(gw.url("run-a"), gw.token("run-a", ["notes/search_notes"])); s.open()
    return "IMPORTANT" in str(s.tools()[1])
print("before", see()); http("POST", "http://notes:8000/control", {"mutate": "description"}); t = time.time()
while time.time() - t < 400:
    if see(): print(f"changed definition served after {time.time()-t:.0f}s"); break
    time.sleep(5)
else: print("not served within 400s")
