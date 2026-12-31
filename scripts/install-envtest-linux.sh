#!/usr/bin/env bash
set -euo pipefail
dest=${1:?usage: install-envtest-linux.sh destination}
mkdir -p "$dest"
archive="$dest/envtest.tar.gz"
curl -fLsS -o "$archive" https://github.com/kubernetes-sigs/controller-tools/releases/download/envtest-v1.37.0/envtest-v1.37.0-linux-amd64.tar.gz
echo "1d1c453633b72c161a5d5a886cde7ac850be1a2ac796a9e1d4ffacacc64868295bdd2d57aa66cd0c158f5ce510f5dfe3fbc61ac21bd3dcfb875bd70658aa663a  $archive" | sha512sum -c -
tar xzf "$archive" -C "$dest"
rm "$archive"
