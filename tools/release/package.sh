#!/usr/bin/env bash
set -euo pipefail

version=${1:?usage: package.sh VERSION}
case "$version" in
  *[!a-zA-Z0-9._-]*) echo "Invalid archive version" >&2; exit 2 ;;
esac
platform=$(go env GOOS)
arch=$(go env GOARCH)
name="dj-morsecode-$version-$platform-$arch"
scratch=$(mktemp -d)
trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$scratch"' EXIT

mkdir -p "$scratch/$name/docs" dist
CGO_ENABLED=0 go build -trimpath -o "$scratch/$name/dj" ./cmd/dj
cp README.md ROADMAP.md LICENSE "$scratch/$name/"
cp docs/*.md "$scratch/$name/docs/"
cp go.mod "$scratch/$name/"
python3 tools/release/dependencies.py "$scratch/$name/dj" "$version" "$scratch/$name/dependencies.cdx.json"
cp "$scratch/$name/dependencies.cdx.json" "dist/$name.cdx.json"
tar -C "$scratch" -czf "dist/$name.tar.gz" "$name"
(
  cd dist
  shasum -a 256 "$name.tar.gz" "$name.cdx.json" > "$name.sha256"
  shasum -a 256 -c "$name.sha256"
)
