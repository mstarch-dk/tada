"""With the policy service stopped, calls must be refused."""
import sys; sys.path.insert(0, "/cfg")
import gw
from mcp import Session
s = Session(gw.url("run-z"), gw.token("run-z", ["tickets/read_ticket"])); s.open()
print("policy service down:", s.tools()[0], "|", s.call("tickets_read_ticket", id="1"))
