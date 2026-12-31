# Security

Report vulnerabilities privately through the repository's security advisory facility. Avoid posting credentials, search documents or exploit details in public issues.

## Trust model

Users who can create or modify SearchCluster resources can cause the controller to read Secrets in that namespace and provision workloads. Restrict this permission to trusted platform operators. Users with SearchBackup or SearchRestore creation rights can trigger expensive operations and access recovery artifacts through configured credentials. Namespace boundaries depend on Kubernetes RBAC and admission policy.

The controller needs Secret get/create/update permissions for scoped key publication. Its chart currently grants these permissions cluster-wide. Use dedicated namespaces and narrow RBAC before deployment. WATCH_NAMESPACES limits observation, not authorization. Protect the controller service account and restrict egress. The workload endpoint uses HTTP inside the cluster. Apply network policies and a trusted service mesh or TLS proxy where confidentiality is required.

The dashboard uses caller Kubernetes bearer tokens over TLS in deployed mode. Kubernetes enforces permissions on each request. Local mode uses the local kubeconfig and binds to loopback. Do not expose local mode to a network. Browser scripts can access in-memory tokens, so serve only trusted assets and protect against cross-site scripting.

Backup artifacts contain search documents and potentially sensitive configuration. Limit bucket access, protect manifests and use independent restore drills. SHA-256 verifies integrity relative to the manifest, which is itself trusted through bucket access. A compromised bucket writer can replace both objects. The backup Job's read-only mount still grants access to the entire cluster PVC. Protect Job creation and image provenance.

## Known gaps

NetworkPolicy enforcement, namespace-scoped RBAC packaging, external secret rotation, automated master-key rotation, comprehensive auditing and independent penetration testing remain outstanding. Upgrade execution is blocked until verified migration paths and maintenance gates exist.
