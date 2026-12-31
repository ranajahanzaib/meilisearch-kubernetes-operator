#!/usr/bin/env bash
set -euo pipefail
# Use a dedicated cluster. The caller explicitly invokes this destructive test.
name=${KIND_NAME:-meiliops-ci}
context="kind-$name"
tmp=$(mktemp -d)
forward=""
cleanup() {
  if [[ -n "$forward" ]]; then kill "$forward" 2>/dev/null || true; fi
  kind delete cluster --name "$name"
  rm -rf "$tmp"
}
if kind get clusters | grep -Fxq "$name"; then
  echo "Refusing to replace existing kind cluster $name" >&2
  exit 1
fi
trap cleanup EXIT
make kind-up KIND_NAME="$name"
make deploy KIND_NAME="$name" IMAGE=meiliops:ci
kubectl --context "$context" create namespace operator-test
kubectl --context "$context" -n operator-test apply -f - <<'YAML'
apiVersion: search.meiliops.io/v1alpha1
kind: SearchCluster
metadata:
  name: product-search
spec:
  version: v1.60.2
  replicas: 1
  generateMasterKey: true
  storage:
    size: 2Gi
  masterKeySecretRef:
    name: master
    key: master-key
  settingsPolicy: Enforce
  indexes:
    - uid: products
      primaryKey: id
      settings:
        filterableAttributes: [tenantId]
  scopedKeys:
    - name: tenant-search
      actions: [search]
      indexes: [products]
      secretName: search-key
      rotationDays: 30
      overlapSeconds: 300
YAML
kubectl --context "$context" -n operator-test wait searchcluster/product-search --for=condition=Ready --timeout=360s
kubectl --context "$context" -n operator-test port-forward svc/product-search 17700:7700 >"$tmp/forward.log" 2>&1 &
forward=$!
for i in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:17700/health >/dev/null 2>&1; then break; fi
  sleep 1
done
KIND_TEST_CONTEXT="$context" python3 test/e2e/search.py
