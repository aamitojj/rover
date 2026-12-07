#!/usr/bin/env python3
"""Static repository-wide source inventory; diagnostics are not runtime proof."""
from pathlib import Path
import re
import sys
from collections import Counter
from html.parser import HTMLParser

root = Path(__file__).resolve().parents[1]
go = sorted(p for p in root.rglob("*.go") if not p.name.endswith("_test.go") and ".git" not in p.parts)
js = sorted((root / "web").rglob("*.js"))
routes = []
for p in go:
    text = p.read_text(encoding="utf-8")
    for m in re.finditer(r'\bHandle(?:Func)?\(\s*"(?:(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) )?(/api/[^"]+)"', text):
        method, path = m.groups()
        parts = path.strip("/").split("/")
        rx = "/" + "/".join(".*" if part.endswith("...}") else "[^/]+" if part.startswith("{") else re.escape(part) for part in parts)
        if path.endswith("/"):
            rx += "(?:/.*)?"
        routes.append((method, re.compile("^" + rx + "$")))

missing_assets = []
for p in (root / "web").rglob("*.html"):
    for path in re.findall(r'(?:src|href)="(/static/[^"?]+)', p.read_text(encoding="utf-8")):
        if not (root / "web" / path.removeprefix("/static/")).is_file():
            missing_assets.append(f"{p.relative_to(root)}: {path}")

class StaticIDParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.ids = Counter()

    def handle_starttag(self, tag, attrs):
        for key, value in attrs:
            if key == "id" and value:
                self.ids[value] += 1

duplicate_ids = []
for p in (root / "web").rglob("*.html"):
    parser = StaticIDParser()
    parser.feed(p.read_text(encoding="utf-8"))
    for ident, count in sorted(parser.ids.items()):
        if count > 1:
            duplicate_ids.append(f"{p.relative_to(root)}: {ident} ({count})")

unmatched = []
calls = 0
for p in js:
    for lineno, line in enumerate(p.read_text(encoding="utf-8").splitlines(), 1):
        for m in re.finditer(r'\bapi\(\s*"(GET|POST|PUT|PATCH|DELETE)"\s*,\s*["\x60](/api/[^"\x60]*)["\x60]\s*(?=[,)])', line):
            method, path = m.groups()
            path = re.sub(r"\$\{[^}]*\}", "example", path).split("?")[0]
            if "$" in path:
                continue
            calls += 1
            if not any((rm is None or rm == method) and rx.fullmatch(path) for rm, rx in routes):
                unmatched.append(f"{p.relative_to(root)}:{lineno}: {method} {path}")

print(f"Scanned {len(go)} production Go files, {len(js)} JavaScript files, {len(routes)} literal API routes, {calls} static/template API calls.")
print("Missing static assets:")
for item in missing_assets:
    print("  " + item)
print("Duplicate static HTML IDs:")
for item in duplicate_ids:
    print("  " + item)
print("Unmatched API calls (review dynamic registration or broken wiring):")
for item in unmatched:
    print("  " + item)

print("Potentially suppressed failures (review candidates; not all are defects):")
for p in go + js:
    for i, line in enumerate(p.read_text(encoding="utf-8").splitlines(), 1):
        if re.search(r"_ = (?:withConfig|recover)\(|catch\s*\([^)]*\)\s*\{\s*\}", line):
            print(f"  {p.relative_to(root)}:{i}: {line.strip()[:160]}")

print("Coverage limitation: dynamic routes, DOM interaction, runtime credentials, and prose require separate review.")
sys.exit(1 if missing_assets or unmatched or duplicate_ids else 0)
