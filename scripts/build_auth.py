#!/usr/bin/env python3
"""Generate the served auth page using the native Noqeri web compiler."""
import argparse
import re
import subprocess
import tempfile
from pathlib import Path
from html.parser import HTMLParser

p = argparse.ArgumentParser()
p.add_argument("compiler")
p.add_argument("--web", type=Path, default=Path("web"))
a = p.parse_args()
web = a.web.resolve()
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    source = root / "app"
    source.mkdir()
    app = source / "main.noqeri"
    app.write_text((web / "auth.noqeri").read_text(encoding="utf-8"), encoding="utf-8")
    subprocess.run([a.compiler, "build", str(app), str(root / "dist")], check=True)
    html = (root / "dist/index.html").read_text(encoding="utf-8")
    body = re.search(r"<body[^>]*>(.*?)</body>", html, re.S)
    if not body:
        raise RuntimeError("Noqeri compiler did not emit a document body")
    markup = body[1]
    # Noqeri may emit its own script; Stashes uses the existing account API adapter.
    markup = re.sub(r"<script\b[^>]*>.*?</script>", "", markup, flags=re.S|re.I)
    class Check(HTMLParser):
        def __init__(self):
            super().__init__()
            self.ids = {}
        def handle_starttag(self, tag, attrs):
            d = dict(attrs)
            if "id" in d:
                self.ids[d["id"]] = (tag, d)
    check = Check()
    check.feed(markup)
    for name in ("auth-title", "auth-description", "auth-form", "auth-email", "auth-password", "auth-username", "username-wrap", "auth-submit", "auth-status", "tab-signin", "tab-signup", "nav-auth"):
        assert name in check.ids, "Missing compiled element: " + name
    assert check.ids["auth-password"][1].get("type") == "password"
    assert check.ids["auth-form"][1].get("method") == "post"
    assert "hidden" in check.ids["username-wrap"][1]
    assert "stashes-shell" in markup
    (web / "auth.html").write_text('<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>Account — Stashes</title><link rel="stylesheet" href="/assets/stashes.css"></head><body>' + markup + '<script src="/assets/app.js" defer></script></body></html>', encoding="utf-8")
    print("PASS: auth.noqeri compiled with all account form controls")
