#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
go mod download
mkdir -p bin
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
root="$stage/adbot"
mkdir -p "$root/licenses" "$root/training"
cp -R README.md LICENSE .env.example .gitignore .dockerignore Dockerfile compose.yaml docs examples deploy scripts cmd internal go.mod go.sum pyproject.toml uv.lock .python-version decisions.tsv "$root/"
cp training/context_holdout.jsonl training/*.py training/*.md training/*.tsv "$root/training/"
goroot=$(go env GOROOT)
if [ -f "$goroot/LICENSE" ]; then
    cp "$goroot/LICENSE" "$root/licenses/Go"
else
    cp "$goroot/../LICENSE" "$root/licenses/Go"
fi
for module in github.com/makiuchi-d/gozxing golang.org/x/text golang.org/x/xerrors; do
    dir=$(go list -m -f '{{.Dir}}' "$module")
    cp "$dir/LICENSE" "$root/licenses/$(basename "$module")"
done
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$root/adbot" ./cmd/adbot
    COPYFILE_DISABLE=1 tar --format=ustar -czf "bin/adbot-linux-$arch.tar.gz" -C "$stage" adbot
done
cd bin
if command -v sha256sum >/dev/null; then
    sha256sum adbot-linux-*.tar.gz > SHA256SUMS
else
    shasum -a 256 adbot-linux-*.tar.gz > SHA256SUMS
fi
