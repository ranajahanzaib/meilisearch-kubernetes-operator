"""Loopback-only synthetic dashboard preview. Never connects to Kubernetes."""
import json
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs

NAMES = [("product-search", "ecommerce", True), ("customer-portal", "customer", True),
         ("documentation-search", "docs", True), ("marketplace-search", "marketplace", False)]
ITEMS = []
for name, namespace, ready in NAMES:
    ITEMS.append({"metadata": {"name": name, "namespace": namespace, "generation": 1},
                  "spec": {"version": "v1.60.2", "storage": {"size": "20Gi"},
                           "masterKeySecretRef": {"name": name + "-master", "key": "master-key"},
                           "indexes": [{"uid": "products"}]},
                  "status": {"currentVersion": "v1.60.2", "readyReplicas": int(ready),
                             "conditions": [{"type": "Ready", "status": str(ready).title(),
                                             "reason": "WorkloadReady" if ready else "WorkloadStarting",
                                             "message": "Synthetic preview condition"}],
                             "indexResults": {"products": "Synced" if ready else "Unobserved"}}})

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        url = urlparse(self.path)
        ns = parse_qs(url.query).get("namespace", [""])[0]
        if url.path == "/api/clusters":
            result = {"items": [x for x in ITEMS if not ns or x["metadata"]["namespace"] == ns]}
        elif url.path in ("/api/events", "/api/backups", "/api/restores", "/api/upgrades"):
            result = {"items": []}
        else:
            self.send_error(404)
            return
        data = json.dumps(result).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(data)

HTTPServer(("127.0.0.1", 8082), Handler).serve_forever()
