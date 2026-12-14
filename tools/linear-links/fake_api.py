"""A stand-in for Linear's GraphQL API, for test.sh.

    python3 fake_api.py MODE PORTFILE LOGFILE

MODE is ok (HONEY-185 has one link from PR 7, one from PR 3 and one made
by hand) or down (every call fails). It writes the port to PORTFILE and one
JSON line per call to LOGFILE: the operation and its variables.
"""
import http.server
import json
import sys

mode, portfile, logfile = sys.argv[1:4]
attachments = [
    {"id": "a-pr7", "metadata": {"source": "proofstack", "pr": 7, "kind": "plan"}},
    {"id": "a-pr3", "metadata": {"source": "proofstack", "pr": 3, "kind": "plan"}},
    {"id": "a-hand", "metadata": {}},
]


class H(http.server.BaseHTTPRequestHandler):
    def reply(self, code, payload):
        data = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        q, v = req["query"], req.get("variables", {})
        op = "issue" if "issue(" in q else "delete" if "attachmentDelete" in q else "create" if "attachmentCreate" in q else "?"
        with open(logfile, "a") as f:
            f.write(json.dumps({"op": op, "vars": v, "auth": self.headers.get("Authorization") == "lin_test"}) + "\n")
        if mode == "down":
            return self.reply(503, {"errors": [{"message": "Service unavailable"}]})
        if self.headers.get("Authorization") != "lin_test":
            return self.reply(400, {"errors": [{"message": "Authentication required"}]})
        if op == "issue":
            if v["id"] != "HONEY-185":
                return self.reply(200, {"errors": [{"message": "Entity not found: Issue"}], "data": None})
            return self.reply(200, {"data": {"issue": {"id": "uuid-185", "attachments": {"nodes": attachments}}}})
        if op == "delete":
            return self.reply(200, {"data": {"attachmentDelete": {"success": True}}})
        if op == "create":
            return self.reply(200, {"data": {"attachmentCreate": {"success": True}}})
        self.reply(400, {"errors": [{"message": "unknown query"}]})

    def log_message(self, *args):
        pass


srv = http.server.HTTPServer(("127.0.0.1", 0), H)
with open(portfile, "w") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
