#!/usr/bin/env bash
set -euo pipefail
context="kind-${KIND_NAME:-meiliops}"
kubectl --context "$context" get --raw /version >/dev/null
for name in product-search customer-portal documentation-search marketplace-search; do
  ns="demo-$name"
  kubectl --context "$context" create namespace "$ns" --dry-run=client -o yaml | kubectl --context "$context" apply -f -
  if ! kubectl --context "$context" -n "$ns" get secret master >/dev/null 2>&1; then
    key=$(openssl rand -hex 32)
    kubectl --context "$context" -n "$ns" create secret generic master --from-literal="master-key=$key"
    unset key
  fi
  kubectl --context "$context" -n "$ns" apply -f - <<YAML
apiVersion: search.meiliops.io/v1alpha1
kind: SearchCluster
metadata:
  name: $name
spec:
  version: v1.60.2
  replicas: 1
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
        searchableAttributes: [name, description]
        filterableAttributes: [tenantId]
YAML
done
