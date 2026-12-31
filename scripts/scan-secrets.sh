#!/usr/bin/env bash
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
case "$(uname -s)" in
  Darwin) os=darwin; checksum_cmd=(shasum -a 256) ;;
  Linux) os=linux; checksum_cmd=(sha256sum) ;;
  *) echo "Unsupported operating system" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=x64 ;;
  *) echo "Unsupported architecture" >&2; exit 1 ;;
esac
base=https://github.com/gitleaks/gitleaks/releases/download/v8.30.1
archive="gitleaks_8.30.1_${os}_${arch}.tar.gz"
curl -fLsS -o "$tmp/$archive" "$base/$archive"
curl -fLsS -o "$tmp/checksums" "$base/gitleaks_8.30.1_checksums.txt"
sum=$(awk -v name="$archive" '$2 == name {print $1}' "$tmp/checksums")
test ${#sum} -eq 64
(cd "$tmp" && echo "$sum  $archive" | "${checksum_cmd[@]}" -c - && tar xzf "$archive")
"$tmp/gitleaks" dir --redact --no-banner .
"$tmp/gitleaks" git --redact --no-banner .
