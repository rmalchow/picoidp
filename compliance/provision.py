#!/usr/bin/env python3
"""Provision the throwaway PicoIDP for the conformance suite, through its own admin API.

Runs in the runner container (compose.yml), on the stack's network. Standard library only.

1. The bootstrap admin signs in to the admin app as a browser would: /admin/login, username, the
   sign-in code mailed to mailpit, a new password (the instance requires no second factor).
2. With that admin session: the test user, and the two confidential clients the plans call
   `client` and `client2` (and `client_secret_post` for that module), all admitting the root folder (everyone).
3. The test user signs in once the same way (code by mail, new password), so the scripted browser
   can sign in with username and password.
4. The plan templates in plans/ are rendered with the client ids, secrets and the password into
   out/run/plans/, the only place the secrets are written.
"""

import html.parser
import http.cookiejar
import json
import os
import pathlib
import re
import secrets
import ssl
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ISSUER = "https://idp.compliance.test"
MAILPIT = "http://mailpit:8025"
SUITE = "https://localhost.emobix.co.uk:8443"
ALIAS = "picoidp"
ROOT = "00000000-0000-0000-0000-000000000001"
USER = "tester"
OUT = pathlib.Path("out/run")

TLS = ssl.create_default_context()
TLS.check_hostname = False
TLS.verify_mode = ssl.CERT_NONE  # the op proxy's certificate is Caddy's self-signed one


class Forms(html.parser.HTMLParser):
    """Collects every form: action and its named inputs with their values."""

    def __init__(self):
        super().__init__()
        self.forms, self.cur = [], None

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "form":
            self.cur = {"action": a.get("action", ""), "fields": {}}
            self.forms.append(self.cur)
        elif tag == "input" and self.cur is not None and a.get("name"):
            if a.get("type") in ("checkbox", "radio") and "checked" not in a:
                return
            self.cur["fields"].setdefault(a["name"], a.get("value") or "")

    def handle_endtag(self, tag):
        if tag == "form":
            self.cur = None


class Browser:
    def __init__(self):
        self.jar = http.cookiejar.CookieJar()
        self.op = urllib.request.build_opener(
            urllib.request.HTTPSHandler(context=TLS), urllib.request.HTTPCookieProcessor(self.jar))
        self.url, self.body = "", ""

    def go(self, url, data=None, method=None, headers=None):
        req = urllib.request.Request(urllib.parse.urljoin(self.url or ISSUER, url), data=data,
                                     method=method, headers=headers or {})
        try:
            with self.op.open(req, timeout=30) as r:
                self.url, self.body = r.geturl(), r.read().decode()
                return r.status
        except urllib.error.HTTPError as e:
            self.url, self.body = e.geturl(), e.read().decode()
            return e.code

    def submit(self, action, **fields):
        p = Forms()
        p.feed(self.body)
        form = next((f for f in p.forms if f["action"] == action), None)
        if form is None:
            sys.exit(f"provision: no form {action} on {self.url}:\n{self.body[:2000]}")
        data = dict(form["fields"], **fields)
        return self.go(action, urllib.parse.urlencode(data).encode(), "POST")

    def api(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        status = self.go(path, data, method, {"Content-Type": "application/json", "Accept": "application/json"})
        if status >= 300:
            sys.exit(f"provision: {method} {path}: {status} {self.body}")
        return json.loads(self.body) if self.body else {}


def mail_code(to, after):
    """The newest sign-in code mailed to `to` after message id `after`."""
    for _ in range(60):
        msgs = json.load(urllib.request.urlopen(f"{MAILPIT}/api/v1/messages?limit=20"))["messages"]
        for m in msgs:
            if m["ID"] != after and any(t["Address"] == to for t in m["To"]):
                text = json.load(urllib.request.urlopen(f"{MAILPIT}/api/v1/message/{m['ID']}"))["Text"]
                code = re.search(r"\b([a-z2-9]{4}-[a-z2-9]{4})\b", text)
                if code:
                    return code.group(1)
        time.sleep(0.5)
    sys.exit(f"provision: no sign-in code for {to} in mailpit")


def last_mail_id():
    msgs = json.load(urllib.request.urlopen(f"{MAILPIT}/api/v1/messages?limit=1"))["messages"]
    return msgs[0]["ID"] if msgs else ""


def first_sign_in(b, login, email, password):
    """Username, the mailed code, a new password, and past the optional enrolment, on a browser
    that has just been sent to the sign-in page."""
    before = last_mail_id()
    b.submit("/login", login=login)
    if "/login/code" not in b.url:
        sys.exit(f"provision: expected the code page for {login}, got {b.url}:\n{b.body[:2000]}")
    b.submit("/login/code", code=mail_code(email, before))
    if "/login/password-new" in b.url:
        b.submit("/login/password-new", new=password, repeat=password)
    if "/login/enrol" in b.url:
        b.submit("/login/enrol")
    if "/oauth2/consent" in b.body:
        b.submit("/oauth2/consent", answer="allow")


SNAP = ["wait", "xpath", "//body", 10, "(?s).+", "update-image-placeholder-optional"]


def snapshots(plan):
    """Expands x-snapshots into per-module browser overrides (see plans/picoidp.json)."""
    spec = plan.pop("x-snapshots", {})
    authorize, logout = plan["browser"]
    issuer_any = {"task": "Snapshot", "match": ISSUER + "/*", "commands": [SNAP]}
    variants = {
        "error": lambda: [{"match": authorize["match"], "tasks": [issuer_any]}, logout],
        "login": lambda: [{"match": authorize["match"], "tasks": [
            dict(t, commands=[SNAP] + t["commands"]) if t["task"] in ("Username", "Password") else t
            for t in authorize["tasks"]]}, logout],
        "logout": lambda: [authorize, {"match": logout["match"], "tasks": [logout["tasks"][0], issuer_any]}],
    }
    plan["override"] = {m: {"browser": variants[kind]()} for kind, mods in spec.items() if kind in variants for m in mods}


def wait_ready():
    for _ in range(120):
        try:
            if urllib.request.urlopen(ISSUER + "/readyz", context=TLS, timeout=5).status == 200:
                return
        except Exception:
            pass
        time.sleep(1)
    sys.exit("provision: the idp did not become ready")


def main():
    wait_ready()
    OUT.mkdir(parents=True, exist_ok=True)

    admin = Browser()
    admin.go("/admin/login")
    first_sign_in(admin, "admin", "admin@compliance.test", secrets.token_urlsafe(18))
    admin.api("GET", "/api/session")

    user = admin.api("POST", f"/api/folders/{ROOT}/users", {
        "username": USER, "email": f"{USER}@compliance.test", "display_name": "Test User",
        "given_name": "Test", "family_name": "User"})

    base = f"{SUITE}/test/a/{ALIAS}"
    clients = {}
    # client3: the client_secret_post module's own client (config key client_secret_post).
    for key in ("client", "client2", "client3"):
        c = admin.api("POST", f"/api/folders/{ROOT}/clients", {
            "client_id": f"conformance-{key}", "display_name": f"Conformance suite ({key})",
            "confidential": True, "grant_types": ["authorization_code", "refresh_token"],
            "redirect_uris": [f"{base}/callback"],
            "post_logout_redirect_uris": [f"{base}/post_logout_redirect"],
            "implicit_consent": True,
            # OpenID Connect Core knows no PKCE and the plans never send it (oidc-conformance).
            "require_pkce": False})
        admin.api("POST", f"/api/clients/{c['id']}/principals", {"principal_id": ROOT})
        clients[key] = {"id": f"conformance-{key}", "secret": c["secret"]}

    password = secrets.token_urlsafe(18)
    tester = Browser()
    tester.go("/login?return=/profile/")
    first_sign_in(tester, USER, f"{USER}@compliance.test", password)

    values = {"USERNAME": USER, "PASSWORD": password, "ALIAS": ALIAS, "ISSUER": ISSUER, "SUITE": SUITE}
    for key, c in clients.items():
        values[key.upper() + "_ID"], values[key.upper() + "_SECRET"] = c["id"], c["secret"]
    (OUT / "plans").mkdir(exist_ok=True)
    for tpl in sorted(pathlib.Path("plans").glob("*.json")):
        text = tpl.read_text()
        for k, v in values.items():
            text = text.replace("${" + k + "}", v)
        plan = json.loads(text)  # a template that no longer parses fails here, not in the suite
        snapshots(plan)
        (OUT / "plans" / tpl.name).write_text(json.dumps(plan, indent=2))
    print(f"provisioned: user {USER} ({user['id']}), clients {', '.join(c['id'] for c in clients.values())}")


if __name__ == "__main__":
    main()
