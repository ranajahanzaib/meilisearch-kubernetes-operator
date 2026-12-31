"""Server-side example. Return only the resulting short-lived token to a client."""
import base64
import hashlib
import hmac
import json
import os
import re
import time

tenant = os.environ["TENANT_ID"]
if not re.fullmatch(r"[A-Za-z0-9_-]{1,64}", tenant):
    raise ValueError("Invalid tenant identifier")
parent = os.environ["MEILI_TENANT_PARENT_KEY"]
uid = os.environ["MEILI_TENANT_PARENT_UID"]

def encode(value):
    return base64.urlsafe_b64encode(value).rstrip(b"=")

header = encode(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
payload = encode(json.dumps({
    "apiKeyUid": uid,
    "exp": int(time.time()) + 300,
    "searchRules": {"products": {"filter": 'tenantId = "' + tenant + '"'}},
}, separators=(",", ":")).encode())
message = header + b"." + payload
signature = encode(hmac.new(parent.encode(), message, hashlib.sha256).digest())
print((message + b"." + signature).decode())
