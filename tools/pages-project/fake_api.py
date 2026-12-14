"""A stand-in for the Cloudflare Pages API, for test.sh.

    python3 fake_api.py MODE PORTFILE LOGFILE

MODE says what the project looks like: exists, other-branch, missing,
race (the create loses to another job), slow (as race, and the project
reads as missing twice more), broken (the create fails) or wrong-token.
It writes the port it listens on to PORTFILE and one line per request
(METHOD PATH) to LOGFILE.
"""
import http.server
import json
import sys

mode, portfile, logfile = sys.argv[1:4]
state = {"made": mode in ("exists", "other-branch"), "misses": 2 if mode == "slow" else 0}
PATH = "/accounts/acct/pages/projects"


class H(http.server.BaseHTTPRequestHandler):
    def reply(self, code, payload):
        data = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def handle_any(self):
        with open(logfile, "a") as f:
            f.write(f"{self.command} {self.path}\n")
        if self.headers.get("Authorization") != "Bearer test-token":
            return self.reply(403, {"success": False, "errors": [{"code": 10000, "message": "Authentication error"}]})
        project = {"name": "demo", "production_branch": "release" if mode == "other-branch" else "main"}
        if self.command == "GET" and self.path == PATH + "/demo":
            if mode in ("race", "slow") and not state["made"]:
                return self.reply(404, {"success": False, "errors": [{"code": 8000007, "message": "Project not found."}]})
            if state["made"] and state["misses"] == 0:
                return self.reply(200, {"success": True, "result": project})
            if state["made"]:
                state["misses"] -= 1
            return self.reply(404, {"success": False, "errors": [{"code": 8000007, "message": "Project not found."}]})
        if self.command == "POST" and self.path == PATH:
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            if mode == "broken":
                return self.reply(500, {"success": False, "errors": [{"code": 8000000, "message": "Internal error"}]})
            if mode in ("race", "slow") or state["made"]:
                state["made"] = True
                return self.reply(409, {"success": False, "errors": [{"code": 8000002, "message": "A project with this name already exists."}]})
            state["made"] = True
            return self.reply(200, {"success": True, "result": {"name": body["name"], "production_branch": body["production_branch"]}})
        self.reply(404, {"success": False, "errors": [{"code": 7003, "message": "No route"}]})

    do_GET = do_POST = handle_any

    def log_message(self, *args):
        pass


srv = http.server.HTTPServer(("127.0.0.1", 0), H)
with open(portfile, "w") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
