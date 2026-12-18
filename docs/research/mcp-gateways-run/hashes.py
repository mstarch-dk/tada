from mcp import Session
s = Session("http://gw:3000/mcp"); s.open()
for t in s.tools()[1]: print(t["name"], t["description"])
