# MeiliOps

A Kubernetes controller and operations console for single-instance Meilisearch workloads.

![MeiliOps overview showing managed clusters and readiness](docs/screenshots/overview.png)

_Dashboard preview with synthetic cluster data. The preview runs locally and never connects to Kubernetes._

**Project status:** The controller, backup agent and read-only cluster console have automated test coverage. Production workload, R2, restore and credential rotation workflows require validation in a representative environment. Guarded migrations remain disabled until a tested compatibility matrix is available. The project has not received an independent security review.

## Quick start

Install Go 1.27.5, Node 22.22.2, pnpm 10.6.3, Docker, kubectl, kind 0.33.0 and Helm 4.3.3.

```sh
make bootstrap
make kind-up
make deploy
make demo
kubectl --context kind-meiliops get searchclusters -A
make dashboard
```

Open http://127.0.0.1:3000. The local dashboard uses the current kubeconfig context. Select the demo context with `kubectl config use-context kind-meiliops` when needed. If port 3000 is occupied, Vite reports its fallback port. The demo creates four workloads and random master keys in dedicated namespaces. The demo requires Docker and kind.

For a synthetic, read-only visual preview, run `make preview`. The preview is clearly labeled and uses a loopback fixture.

## Screenshots

The overview shows cluster inventory and readiness at a glance. The mobile capture shows the same inventory at a narrow viewport.

| Overview                                                     | Mobile overview                                                    |
| ------------------------------------------------------------ | ------------------------------------------------------------------ |
| ![Desktop dashboard overview](docs/screenshots/overview.png) | ![Mobile dashboard overview](docs/screenshots/mobile-overview.png) |

## Architecture

```mermaid
flowchart LR
  U[Platform engineer] --> D[MeiliOps dashboard]
  U --> K[Kubernetes API]
  D -->|Caller Kubernetes token| K
  K --> C[Controller manager]
  C --> W[Deployment and Service]
  W --> P[Retained PVC]
  C --> M[Meilisearch API]
  C --> J[Backup Job]
  J -->|Read-only dump| P
  J --> R[Cloudflare R2]
```

Kubernetes resources remain authoritative. The dashboard is optional. A single writer uses a Recreate deployment strategy. The controller preserves PVCs after cluster deletion and refuses to adopt a retained volume with a different cluster UID.

## Capabilities

- SearchCluster provisions a Service, Deployment and retained PVC; verifies the running version and reports readiness.
- Declarative index creation and settings reconciliation support Observe and Enforce policies, with asynchronous task tracking.
- Scoped search keys support explicit index lists, Secret publication and scheduled overlap rotation. Master Secret changes are blocked pending coordinated maintenance.
- SearchBackup creates a logical dump, observes its task, and runs a volume-affined upload Job. The agent streams multipart uploads, downloads the result to verify SHA-256, and publishes a manifest. A verified upload does not establish a successful restore drill.
- UTC cron schedules create deterministic backup resources. Missed minutes are skipped.
- SearchRestore creates an isolated cluster with a checksum-verifying init container. It requires the source version and compares index counts and settings with post-dump observations after readiness. These checks cannot prove document equality.
- SearchUpgrade records a configuration fingerprint and blocks unverified migrations.
- The optional dashboard reads actual Kubernetes resources using the caller's permissions. Backup requests use the caller's Kubernetes create permission.

## Deployment

Build images in your own registry and supply their immutable digests to Helm. No images are published by the local build.

```sh
docker build -t REGISTRY/meiliops:VERSION .
docker build -f Dockerfile.dashboard -t REGISTRY/meiliops-dashboard:VERSION .
helm upgrade --install meiliops charts/meilisearch-operator \
  --namespace meiliops-system --create-namespace \
  --set image.repository=REGISTRY/meiliops --set image.tag=VERSION
```

The chart installs CRDs on first install. Helm does not upgrade files in `crds/` automatically. Review and apply updated CRDs explicitly before upgrading the controller. Uninstalling the chart does not remove retained PVCs or backup objects. Deleting CRDs deletes their resources.

See [operations](docs/operations.md), [security](SECURITY.md), [dependencies](docs/dependencies.md), [research](docs/research/existing-operators.md), and [contributing](CONTRIBUTING.md).

## Verification

```sh
make test
make lint
make build
KUBEBUILDER_ASSETS=/path/to/envtest/bin make test-integration
make test-e2e
make helm-package
```

The screenshots show synthetic preview data. The actual Kubernetes workflows require a configured cluster. The local preview demonstrates dashboard navigation, cluster filtering, readiness summaries and detail views without connecting to a cluster.

## Limitations

The controller libraries target Kubernetes 1.37. Kubernetes 1.38 compatibility, production workload behavior, live R2 transfers, tenant isolation, restore drills and upgrade paths have not been validated. Automatic master-key rotation, backup retention deletion, verified upgrade migrations and traffic cutover are not provided. Restore requires manual query and document-content validation before cutover. The dashboard does not provide a complete metrics view or upgrade approval actions. Its restore wizard validates requests through Kubernetes before submission. Chart RBAC is cluster-wide even when watch namespaces are configured. Independent security review and failure-injection testing are outstanding.

## License & Custom Work

[![Hire me](https://img.shields.io/badge/Open%20to%20work-work%40withrana.com-brightgreen)](mailto:work@withrana.com) [![LinkedIn](https://img.shields.io/badge/LinkedIn-workwithrana-0A66C2?style=flat&logo=linkedin&logoColor=white)](https://www.linkedin.com/in/workwithrana)
[![Upwork](https://img.shields.io/badge/Upwork-Hire%20Me-14A800?style=flat&logo=upwork&logoColor=white)](https://www.upwork.com/freelancers/~01bbcf6edb91a8df5f)
[![Contra](https://img.shields.io/badge/Contra-Hire%20Me-000000?style=flat)](https://contra.com/ranajahanzaib/)

**License:** MIT, see [LICENSE](LICENSE). Free for personal, academic, and commercial use.

**Author:** Rana Jahanzaib

**Need this built for your stack?** Email me what you’re working on: work@withrana.com
