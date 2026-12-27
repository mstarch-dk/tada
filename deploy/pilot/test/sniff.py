"""Look for a text in what passes the network interfaces, for some seconds.

Prints a line for each interface: its name, how many packets passed, and whether
the text was readable in one of them. dev/kind/encryption-test.sh uses it too.
Usage: sniff.py <seconds> <text>
"""

import socket
import sys
import time

ETH_P_ALL = 3
end, text = time.monotonic() + float(sys.argv[1]), sys.argv[2].encode()
packets, readable = {}, set()
with socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.htons(ETH_P_ALL)) as s:
    s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 16 << 20)
    while (left := end - time.monotonic()) > 0:
        s.settimeout(left)
        try:
            data, address = s.recvfrom(65535)
        except TimeoutError:
            break
        name = address[0]
        packets[name] = packets.get(name, 0) + 1
        if text in data:
            readable.add(name)
for name, count in sorted(packets.items()):
    print(name, count, "readable" if name in readable else "unreadable")
