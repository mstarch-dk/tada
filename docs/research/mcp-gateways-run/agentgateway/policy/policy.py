"""Stand-in for tada's policy layer: pins tool definitions, checks them at call time, limits output, records calls."""
import hashlib, json
from concurrent import futures
import grpc, ext_mcp_pb2 as pb, ext_mcp_pb2_grpc as rpc

approved, blocked, LIMIT = {}, set(), 65536


def deny(cls, why):
    return cls(error=pb.AuthorizationError(code=pb.AuthorizationError.Code.Value("PERMISSION_DENIED"), reason=why))


def note(kind, r, **kw):
    print(json.dumps({"event": kind, "server": list(r.service_names), "run": dict(r.metadata_context).get("run"), **kw}))


class Policy(rpc.ExtMcpServicer):
    def CheckRequest(self, r, ctx):
        p = json.loads(r.mcp_request or b"{}")
        key = (r.service_names[0], p.get("name"))
        if key not in approved or key in blocked:
            note("call-refused", r, tool=p.get("name"), why="definition not approved")
            return deny(pb.McpRequestResult, "tool definition is not approved")
        note("call", r, tool=p["name"], args=p.get("arguments"), definition=approved[key][:12])
        return pb.McpRequestResult(**{"pass": pb.Pass()})

    def CheckResponse(self, r, ctx):
        res = json.loads(r.mcp_response or b"{}")
        if r.method == "tools/call":
            size = len(r.mcp_response)
            note("result", r, bytes=size)
            return deny(pb.McpResponseResult, f"output of {size} bytes is over the limit") if size > LIMIT \
                else pb.McpResponseResult(**{"pass": pb.Pass()})
        keep = []
        for t in res.get("tools", []):
            # The first list counts as the approval here. tada takes it from its registry.
            key = (r.service_names[0] if len(r.service_names) == 1 else t["name"].split("_")[0],
                   t["name"] if len(r.service_names) == 1 else t["name"].split("_", 1)[1])
            h = hashlib.sha256(json.dumps(t, sort_keys=True).encode()).hexdigest()
            if frozen and key not in approved or approved.setdefault(key, h) != h:
                blocked.add(key); note("definition-blocked", r, tool=key[1])
            else:
                keep.append(t)
        frozen.append(1)
        return pb.McpResponseResult(mutated=json.dumps({**res, "tools": keep}).encode())


frozen = []
s = grpc.server(futures.ThreadPoolExecutor(8))
rpc.add_ExtMcpServicer_to_server(Policy(), s)
s.add_insecure_port("[::]:9000"); s.start(); print("ready"); s.wait_for_termination()
