# Operations

## Cluster configuration

Apply [the cluster example](../config/samples/cluster.yaml) after creating its master Secret with at least 16 random bytes. The Secret must be in the same namespace. Use an external secret manager in production. For local development, create the Secret and apply the sample.

```sh
kubectl create secret generic product-search-master --from-literal=master-key="$(openssl rand -hex 32)"
kubectl apply -f config/samples/cluster.yaml
kubectl get searchcluster product-search -o yaml
```

The default settings policy is Observe. Enforce updates only declared settings and creates missing indexes. Array ordering is currently significant. Unmanaged indexes and settings are never deleted. Inspect status.pendingTasks and status.indexResults for progress.

## Credentials

Scoped keys support the search action and explicit index names. Add entries under `spec.scopedKeys` with name, actions, indexes, secretName, rotationDays and overlapSeconds. Indexes must exist before verification. The output Secret contains the api-key field. Changing scope requires a new named policy. Revocation of removed policies is currently manual. Treat the master Secret as immutable during normal operation. A change blocks reconciliation because existing Meilisearch API keys are invalidated by master-key rotation. Coordinate application maintenance, take a recovery backup, rotate the master, recreate scoped keys and reload applications manually.

Tenant tokens are signed server-side using a scoped parent search key. Follow the [upstream tenant token specification](https://www.meilisearch.com/docs/learn/security/tenant_tokens). Restrict each index search rule with a tenantId filter, make tenantId filterable, and use short expiration. See [the server-side signing example](../examples/tenant_token.py). Never deliver the parent signing key to browsers. Verify isolation with independent tenant test accounts before deployment.

## Backups

Configure `spec.backupDestination` with bucket, prefix and credentialsSecret. The Secret must contain R2_ACCOUNT_ID, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY. Scope the R2 token to the intended bucket and prefix where supported. Enable TLS verification and restrict network egress to the account's R2 endpoint.

Set `spec.backupSchedule` to a five-field UTC cron expression. The controller skips missed minutes. Use [the backup example](../config/samples/backup.yaml) for a manual request. The manager requires BACKUP_AGENT_IMAGE to reference the operator image containing /backup-agent. Jobs run beside the workload on the same node and mount its PVC read-only. The manifest is stored next to the dump with a .manifest.json suffix. Verify status.phase before relying on the artifact. No automatic retention deletion is enabled. Retain at least one independently restore-tested artifact.

## Restore runbook

Create a new target master Secret and use [the restore example](../config/samples/restore.yaml). Select a verified backup and a fresh target name with sufficient space for both the dump and rebuilt database. The initial version must match the backup version. The controller refuses to overwrite an existing target. Monitor SearchRestore and the target deployment. Validated means index counts, document counts and settings hashes match observations collected after the dump task. These observations are not transactional with the dump and cannot prove document equality. A mismatch reports ValidationFailed. Verify representative queries and document contents before switching traffic. Preserve the source workload and artifact. Do not redirect traffic automatically.

## Upgrade and recovery

The controller blocks direct version changes and every SearchUpgrade migration until a compatibility matrix is verified on a real cluster. There are no verified upgrade paths in this release. Do not replace an image against an existing database. A safe future migration requires application write quiescence, drained tasks, a fresh verified dump, an isolated target, validation and explicit cutover approval. Direct Pod access and external ingress can bypass application maintenance controls.

If reconciliation fails, inspect resource conditions and controller logs. Check Secret references, PVC binding, storage class expansion support, workload readiness and version verification. Inspect backup Job logs without printing credentials. If a dump request outcome is unknown, inspect Meilisearch tasks before creating another backup. Keep original PVCs and recovery artifacts. Never start an older binary against a potentially migrated database.

## GitOps and dashboard

Store resource manifests in Git and manage Secrets separately. Exclude status and controller-generated resources from GitOps ownership. A retained PVC needs deliberate recovery by an administrator before reuse.

For production dashboard use, enable dashboard.image and dashboard.tlsSecret in the chart. The TLS Secret must contain tls.crt and tls.key. The service listens on 8443. Supply a Kubernetes bearer token with only the permissions required for the requested resources. The server forwards that token to Kubernetes for authorization. Grant create on SearchBackup only to operators authorized to request backups. Tokens are held in browser memory and are never persisted. Use short-lived tokens and a trusted TLS endpoint. The dashboard service account has no application RBAC grants.

## Compatibility and verification

The Go client libraries target Kubernetes 1.37. The target 1.38 cluster has not been exercised. The available kind 0.33.0 release lists 1.37.0 as its newest node image. Envtest was exercised with 1.37.0. No HA or distributed replication is provided.

## Local cluster testing

Run `make test-kind` with Docker, kind 0.33.0, Helm 4.3.3 and kubectl installed. The test creates and removes its own dedicated kind cluster, refusing to replace an existing cluster of the same name. It checks provisioning, tenant isolation and settings drift repair. This test requires a working Docker daemon.
