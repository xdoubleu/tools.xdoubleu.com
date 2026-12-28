"""Answers as Cloudflare does with made-up settings, for plan_cloudflare.sh.

An address it doesn't know is a 404 that names it: add it to ANSWERS.
"""

import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

POCKET_ID = {"id": "pocket", "name": "Pocket ID", "type": "oidc", "config": {"client_id": "x"}}
CLOUDFLARE = {"id": "account", "name": "Cloudflare", "type": "cloudflare", "config": {}}
ENROLLMENT = {"id": "enrollment", "name": "Device enrollment", "type": "warp"}
TUNNEL = {"id": "tunnel", "name": "server"}
ANSWERS = {
    "access/identity_providers": [POCKET_ID, CLOUDFLARE],
    "access/identity_providers/pocket": POCKET_ID,
    "access/identity_providers/account": CLOUDFLARE,
    "access/apps": [ENROLLMENT],
    "access/apps/enrollment": ENROLLMENT,
    "access/service_tokens": [{"id": "deploys", "name": "GitHub deploys"}],
    "access/organizations": {"name": "test", "auth_domain": "test.cloudflareaccess.com"},
    "cfd_tunnel": [TUNNEL],
    "cfd_tunnel/tunnel": TUNNEL,
    "devices/settings": {},
    "devices/policy": {},
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        path, _, query = self.path.partition("?")
        path = path.partition("/accounts/account/")[2]
        result = ANSWERS.get(path)
        known = result is not None
        if isinstance(result, list) and "page=" in query and "page=1" not in query.split("&"):
            result = []
        errors = [] if known else [{"code": 404, "message": f"pretend_cloudflare.py has no {path}"}]
        body = json.dumps({"success": known, "errors": errors, "messages": [], "result": result})
        self.send_response(200 if known else 404)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(body.encode())

    def log_message(self, *args):
        pass


server = HTTPServer(("127.0.0.1", 0), Handler)
with open(sys.argv[1], "w") as port:
    port.write(str(server.server_port))
server.serve_forever()
