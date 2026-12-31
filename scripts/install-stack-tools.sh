#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$root/.tools/bin"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
case "$(uname -s)" in Darwin) os=darwin; title=Darwin;; Linux) os=linux; title=Linux;; *) echo "Unsupported OS" >&2; exit 1;; esac
case "$(uname -m)" in arm64|aarch64) arch=arm64; gorearch=arm64;; x86_64|amd64) arch=amd64; gorearch=x86_64;; *) echo "Unsupported architecture" >&2; exit 1;; esac
cd "$tmp"
fetch() { curl --fail --location --silent --show-error --output "$2" "$1"; }
verify() {
  local file=$1 checksums=$2
  local sum
  sum=$(awk -v file="$file" '$2 == file {print $1}' "$checksums")
  test ${#sum} -eq 64 || { echo "Checksum missing for $file" >&2; exit 1; }
  echo "$sum  $file" | shasum -a 256 -c -
}
lint=golangci-lint-2.16.0-${os}-${arch}.tar.gz
base=https://github.com/golangci/golangci-lint/releases/download/v2.16.0
fetch "$base/$lint" "$lint"
fetch "$base/golangci-lint-2.16.0-checksums.txt" lint-checksums
verify "$lint" lint-checksums
tar xzf "$lint"
cp "golangci-lint-2.16.0-${os}-${arch}/golangci-lint" "$root/.tools/bin/"
base=https://github.com/kubernetes-sigs/kubebuilder/releases/download/v4.16.0
builder=kubebuilder_${os}_${arch}
fetch "$base/$builder" "$builder"
fetch "$base/checksums.txt" builder-checksums
verify "$builder" builder-checksums
cp "$builder" "$root/.tools/bin/kubebuilder"
chmod +x "$root/.tools/bin/kubebuilder"
base=https://github.com/goreleaser/goreleaser/releases/download/v2.20.6
archive=goreleaser_${title}_${gorearch}.tar.gz
fetch "$base/$archive" "$archive"
fetch "$base/checksums.txt" gore-checksums
verify "$archive" gore-checksums
mkdir goreleaser
tar xzf "$archive" -C goreleaser
cp goreleaser/goreleaser "$root/.tools/bin/"
