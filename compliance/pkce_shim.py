#!/usr/bin/env python3
"""Diagnostic only (PKCE_SHIM=1 in run.sh): a pass-through proxy that adds PKCE where the suite
sends none.

PicoIDP requires PKCE (S256) on every authorization request; the OpenID Connect Core plans never
send it, so without this almost every module stops at the authorization endpoint. With the shim
between the TLS proxy and the idp, an authorization request without code_challenge gets one derived
from a fixed verifier, and a code exchange without code_verifier gets that verifier. Everything else
passes unchanged. Results of a shim run show what would fail beyond PKCE; they are never valid for
certification. Standard library only.
"""

import base64
import hashlib
import http.client
import http.server
import urllib.parse

UPSTREAM = ("idp", 8080)
VERIFIER = "conformance-dry-run-fixed-pkce-verifier-0123456789abcdef"
CHALLENGE = base64.urlsafe_b64encode(hashlib.sha256(VERIFIER.encode()).digest()).rstrip(b"=").decode()
HOP = {"connection", "keep-alive", "transfer-encoding", "te", "trailer", "upgrade", "proxy-connection"}


class Shim(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def forward(self):
        path, body = self.path, None
        length = int(self.headers.get("Content-Length") or 0)
        if length:
            body = self.rfile.read(length)
        u = urllib.parse.urlsplit(path)
        if u.path == "/oauth2/authorize":
            q = urllib.parse.parse_qsl(u.query, keep_blank_values=True)
            if not any(k == "code_challenge" for k, _ in q):
                q += [("code_challenge", CHALLENGE), ("code_challenge_method", "S256")]
                path = urllib.parse.urlunsplit(u._replace(query=urllib.parse.urlencode(q)))
        elif u.path == "/oauth2/token" and body is not None:
            f = urllib.parse.parse_qsl(body.decode(), keep_blank_values=True)
            if ("grant_type", "authorization_code") in f and not any(k == "code_verifier" for k, _ in f):
                body = urllib.parse.urlencode(f + [("code_verifier", VERIFIER)]).encode()
        headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP and k.lower() != "content-length"}
        if body is not None:
            headers["Content-Length"] = str(len(body))
        conn = http.client.HTTPConnection(*UPSTREAM, timeout=60)
        conn.request(self.command, path, body=body, headers=headers)
        r = conn.getresponse()
        data = r.read()
        self.send_response(r.status, r.reason)
        for k, v in r.getheaders():
            if k.lower() not in HOP and k.lower() != "content-length":
                self.send_header(k, v)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        conn.close()

    do_GET = do_POST = do_HEAD = do_OPTIONS = do_PUT = do_PATCH = do_DELETE = forward

    def log_message(self, *args):  # the idp logs every request already
        pass


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("", 8080), Shim).serve_forever()
