"""Verify the disposable v2 cabinet through its published loopback ports."""
import json
import re
import sys
import time
from pathlib import Path
from urllib.request import build_opener, ProxyHandler, Request

client = build_opener(ProxyHandler({}))


def read(address, path, method="GET", body=None, token=None, revision=None):
    if not re.fullmatch(r"127\.0\.0\.1:[0-9]+", address):
        raise ValueError("Expected an isolated loopback port")
    req = Request("http://" + address + path, method=method)
    if body is not None:
        req.add_header("Content-Type", "application/json")
        req.data = json.dumps(body).encode()
    if token:
        req.add_header("Authorization", "Bearer " + token)
    if revision is not None:
        req.add_header("If-Match", str(revision))
    with client.open(req, timeout=10) as response:
        return response.read() if path == "/" else json.load(response)


def mail_code(mail):
    for _ in range(40):
        messages = read(mail, "/api/v1/messages")["messages"]
        if messages:
            letter = read(mail, "/api/v1/message/" + messages[0]["ID"])
            match = re.search(r"\b[0-9]{6}\b", letter["Text"])
            if match:
                return match.group()
            raise ValueError("Confirmation code missing")
        time.sleep(0.25)
    raise TimeoutError("Confirmation email missing")


survey = {"greeting": "Здравствуйте!", "questions": [{"id": "q", "text": "Что заказать?"}]}
mode, state, web, *ports = sys.argv[1:]
read(web, "/healthz")
if b'id="root"' not in read(web, "/"):
    raise ValueError("Missing web application")

if mode == "create":
    mail, swagger = ports
    if "/api/v2/bots" not in read(swagger, "/openapi.json")["paths"]:
        raise ValueError("Missing Swagger contract")
    challenge = read(web, "/api/v2/auth/challenges", "POST", {"email": "owner@example.test"})
    session = read(web, "/api/v2/auth/sessions", "POST", {
        "intent": "register", "name": "Анна", "challenge_id": challenge["challenge_id"],
        "code": mail_code(mail),
    })
    token = session["access_token"]
    bot = read(web, "/api/v2/bots", "POST", {"name": "Цветы", "template_id": "orders"}, token)
    path = "/api/v2/bots/" + bot["id"]
    read(web, path + "/survey", "PUT", survey, token, bot["revision"])
    Path(state).write_text(json.dumps([path, token]))
elif mode == "verify":
    path, token = json.loads(Path(state).read_text())
    orders = read(web, path + "/orders", token=token)["items"]
    if len(orders) != 1 or orders[0]["id"] != "smoke" or orders[0]["answers"][0]["answer"] != "Букет":
        raise ValueError("Order did not survive restart")
else:
    raise ValueError("Unknown smoke mode")
if read(web, path + "/survey", token=token) != survey:
    raise ValueError("Survey mismatch")
