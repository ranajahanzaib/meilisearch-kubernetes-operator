"""Exercise the real Meilisearch API through the test's loopback port forward."""
import base64
import hashlib
import hmac
import json
import os
import subprocess
import time
import urllib.request

context = os.environ["KIND_TEST_CONTEXT"]

def secret(name, key):
    raw = subprocess.check_output([
        "kubectl", "--context", context, "-n", "operator-test", "get", "secret", name, "-o", "json",
    ])
    return base64.b64decode(json.loads(raw)["data"][key]).decode()

master = secret("master", "master-key")
def request(method, path, body=None, token=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request("http://127.0.0.1:17700" + path, data=data, method=method,
                                 headers={"Authorization": "Bearer " + (token or master),
                                          "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=20) as response:
        return json.load(response)

def wait_until(fn, timeout=180):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        try:
            value = fn()
            if value:
                return value
        except (subprocess.CalledProcessError, OSError, KeyError):
            pass
        time.sleep(2)
    raise TimeoutError("condition did not become true")

wait_until(lambda: request("GET", "/indexes/products/settings").get("filterableAttributes") == ["tenantId"])
task = request("POST", "/indexes/products/documents", [
    {"id": 1, "tenantId": "alpha", "name": "Alpha product"},
    {"id": 2, "tenantId": "beta", "name": "Beta product"},
])
def completed():
    result = request("GET", "/tasks/" + str(task["taskUid"]))
    if result["status"] == "failed":
        raise RuntimeError("indexing failed")
    return result["status"] == "succeeded"
wait_until(completed)
parent = wait_until(lambda: secret("search-key", "api-key"))
cluster = subprocess.check_output([
    "kubectl", "--context", context, "-n", "operator-test", "get", "searchcluster",
    "product-search", "-o", "json",
])
uid = json.loads(cluster)["status"]["keyStates"]["tenant-search"]["uid"]

def encode(data):
    return base64.urlsafe_b64encode(data).rstrip(b"=")
header = encode(b'{"alg":"HS256","typ":"JWT"}')
payload = encode(json.dumps({"apiKeyUid": uid, "exp": int(time.time()) + 300,
                             "searchRules": {"products": {"filter": 'tenantId = "alpha"'}}},
                            separators=(",", ":")).encode())
message = header + b"." + payload
token = (message + b"." + encode(hmac.new(parent.encode(), message, hashlib.sha256).digest())).decode()
hits = request("POST", "/indexes/products/search", {"q": ""}, token)["hits"]
assert [hit["tenantId"] for hit in hits] == ["alpha"], "tenant isolation failed"
drift = request("PATCH", "/indexes/products/settings", {"filterableAttributes": []})
def drift_applied():
    result = request("GET", "/tasks/" + str(drift["taskUid"]))
    if result["status"] == "failed":
        raise RuntimeError("drift injection failed")
    return result["status"] == "succeeded"
wait_until(drift_applied)
wait_until(lambda: request("GET", "/indexes/products/settings").get("filterableAttributes") == ["tenantId"])
print("Provisioning, indexing, scoped search, tenant isolation and drift repair passed")
