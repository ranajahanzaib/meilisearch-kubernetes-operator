# Engineering rules

Kubernetes resources are authoritative. Never mutate or delete unowned resources.
Use one writer per volume. Preserve data on deletion. Block unsafe upgrades.
Never expose secrets in logs, status, or dashboard responses.
Verify dependency versions against upstream releases and the controller-runtime matrix.
Run Go tests and integration tests against a real API server where available.
