#!/usr/bin/env python3
"""Sync the local uikittest assets without overwriting CookIndex adapters."""
import argparse
import hashlib
import json
import re
import subprocess
from pathlib import Path

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("source", nargs="?", type=Path, default=root.parent / "uikittest")
args = parser.parse_args()
source = args.source.resolve()
revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=source, text=True).strip()
dirty = subprocess.check_output(["git", "status", "--short", "--", "ui"], cwd=source, text=True).splitlines()
destination = root / "internal" / "ui"
records = {}
for original in sorted((source / "ui" / "assets").iterdir()):
    if not original.is_file():
        continue
    relative = Path("assets") / original.name
    target = destination / relative
    data = original.read_bytes()
    extra_icons = []
    if original.name == "icons.svg" and target.exists():
        upstream = data.decode()
        upstream_ids = set(re.findall(r'<symbol\s+id="([^"]+)"', upstream))
        extras = []
        for symbol in re.findall(r"<symbol\b.*?</symbol>", target.read_text(), re.DOTALL):
            name = re.search(r'\bid="([^"]+)"', symbol).group(1)
            if name not in upstream_ids:
                extra_icons.append(name)
                extras.append("  " + symbol + "\n")
        data = upstream.replace("</svg>", "".join(extras) + "</svg>").encode()
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(data)
    records[str(relative)] = {"sha256": hashlib.sha256(data).hexdigest()}
    if extra_icons:
        records[str(relative)]["application_icons"] = extra_icons
for original in sorted((source / "ui" / "templates").glob("*.html")):
    if original.name == "page.html":
        continue
    relative = Path("templates") / original.name
    data = original.read_bytes()
    (destination / relative).write_bytes(data)
    records[str(relative)] = {"sha256": hashlib.sha256(data).hexdigest()}

# Framework policy shared with the adapter; ui.go and page.html remain local.
for name in ["view_actions.go"]:
    data = (source / "ui" / name).read_bytes()
    (destination / name).write_bytes(data)
    records[name] = {"sha256": hashlib.sha256(data).hexdigest()}

manifest = {
    "source": "uikittest/ui",
    "revision": revision,
    "local_source_changes": dirty,
    "compatibility_adapters": ["internal/ui/ui.go", "internal/ui/templates/page.html"],
    "files": records,
}
(root / "docs" / "uikittest-version.json").write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n")
print(f"Synced {len(records)} framework files from {revision[:7]}; adapters preserved.")
