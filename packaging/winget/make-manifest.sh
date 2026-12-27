#!/usr/bin/env bash
# Build winget manifest files for a stable Rover release.
# Usage: packaging/winget/make-manifest.sh <version> [--license "<license name>"]
# Example: packaging/winget/make-manifest.sh 0.9.2
# Output: packaging/winget/out/<version>/ (not committed). Nothing is submitted.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="aamitojj/rover"
version="${1:-}"
license="LICENSE NOT CHOSEN YET"
shift || true
while [ $# -gt 0 ]; do
  case "$1" in
    --license) license="${2:?--license needs a value}"; shift 2 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "usage: $0 <stable version, for example 0.9.2> [--license NAME]" >&2
  echo "pre-release versions such as 0.10.0-beta.7 are not accepted" >&2
  exit 2
fi

api="https://api.github.com/repos/$repo/releases/tags/v$version"
meta="$(curl -fsSL "$api")" || { echo "release v$version not found" >&2; exit 1; }
read -r prerelease draft release_date < <(python3 -c '
import json, sys
r = json.load(sys.stdin)
print(str(r.get("prerelease")).lower(), str(r.get("draft")).lower(), (r.get("published_at") or "")[:10])
' <<<"$meta")
if [ "$prerelease" != "false" ] || [ "$draft" != "false" ]; then
  echo "v$version is a pre-release or draft. winget listings should use a stable release." >&2
  exit 1
fi

asset="Rover-Setup-$version.exe"
out="$here/out/$version"
mkdir -p "$out"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
echo "Downloading $asset from release v$version..."
curl -fsSL -o "$tmp/$asset" "https://github.com/$repo/releases/download/v$version/$asset"
sha="$(sha256sum "$tmp/$asset" | cut -d' ' -f1 | tr 'a-f' 'A-F')"

# Compare with the release's SHA256SUMS.txt when it is published.
if curl -fsSL -o "$tmp/SHA256SUMS.txt" "https://github.com/$repo/releases/download/v$version/SHA256SUMS.txt"; then
  want="$(awk -v f="$asset" '$2 == f || $2 == "*"f {print toupper($1)}' "$tmp/SHA256SUMS.txt")"
  if [ -z "$want" ]; then
    echo "warning: $asset is not listed in SHA256SUMS.txt" >&2
  elif [ "$want" != "$sha" ]; then
    echo "error: downloaded $asset does not match SHA256SUMS.txt" >&2
    exit 1
  else
    echo "SHA-256 matches SHA256SUMS.txt."
  fi
fi

for t in "$here"/templates/*.yaml; do
  name="$(basename "$t")"
  VERSION="$version" SHA256="$sha" RELEASE_DATE="$release_date" LICENSE="$license" \
    python3 - "$t" "$out/$name" <<'PY'
import os, sys
src, dst = sys.argv[1], sys.argv[2]
text = open(src, encoding="utf-8").read()
for key in ("VERSION", "SHA256", "RELEASE_DATE", "LICENSE"):
    value = os.environ[key].replace('"', "'")
    text = text.replace("${" + key + "}", value)
open(dst, "w", encoding="utf-8").write(text)
PY
done

python3 - "$out" <<'PY'
import sys, pathlib, yaml
out = pathlib.Path(sys.argv[1])
for f in sorted(out.glob("*.yaml")):
    yaml.safe_load(f.read_text(encoding="utf-8"))
    print("YAML OK:", f.name)
PY

echo "SHA-256 of $asset: $sha"
echo "Manifests written to $out"
if [ "$license" = "LICENSE NOT CHOSEN YET" ]; then
  echo "Note: License is a placeholder. Choose a license and rerun with --license \"<name>\"."
fi
