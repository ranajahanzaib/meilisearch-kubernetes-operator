# Dependency verification

Versions were checked against official release tags, Go module metadata, npm registry metadata and Docker registry manifests.

| Component          | Version | Verification                                                                        |
| ------------------ | ------- | ----------------------------------------------------------------------------------- |
| Go                 | 1.27.5  | https://go.dev/dl/?mode=json&include=all                                            |
| Kubebuilder        | v4.16.0 | https://github.com/kubernetes-sigs/kubebuilder/releases/tag/v4.16.0                 |
| controller-runtime | v0.25.3 | https://github.com/kubernetes-sigs/controller-runtime/releases/tag/v0.25.3          |
| Kubernetes target  | v1.38.0 | https://github.com/kubernetes/kubernetes/releases/tag/v1.38.0                       |
| Helm               | v4.3.3  | https://github.com/helm/helm/releases/tag/v4.3.3                                    |
| Meilisearch        | v1.60.2 | https://github.com/meilisearch/meilisearch/releases/tag/v1.60.2                     |
| kind               | v0.33.0 | https://github.com/kubernetes-sigs/kind/releases/tag/v0.33.0                        |
| envtest            | v1.37.0 | https://github.com/kubernetes-sigs/controller-tools/blob/HEAD/envtest-releases.yaml |
| controller-gen     | v0.23.0 | https://github.com/kubernetes-sigs/controller-tools/releases/tag/v0.23.0            |

The upstream controller-runtime and Kubebuilder modules both reference Kubernetes libraries v0.37.0. The project uses those versions together. The Kubebuilder 4.16.0 scaffold uses controller-runtime v0.25.0 with Kubernetes v0.37.0. Controller-runtime v0.25.3 retains that Kubernetes version. `PROJECT` records the scaffold metadata, and controller-gen produces the CRDs. The available kind release has no 1.38 node image, and the envtest index has no 1.38 binaries. Local validation uses 1.37. Kubernetes 1.38 compatibility remains unverified.

Go dependencies are pinned in [go.mod](../go.mod) and [go.sum](../go.sum), including AWS SDK for Go v2, S3, credentials, cron and UUID. Frontend exact versions are in [package.json](../web/package.json) and [pnpm-lock.yaml](../web/pnpm-lock.yaml). Versions were obtained from the npm registry's stable latest tags and installed with pnpm 10.6.3. Node 22.22.2 is used for builds. No prerelease versions were intentionally selected.

Production build bases and the v1.60.2 workload image are pinned by registry digest. Other workload versions use tags and require review before deployment. R2 is accessed through the account-specific S3-compatible HTTPS endpoint.

## Additional tooling

- golangci-lint v2.16.0 — https://github.com/golangci/golangci-lint/releases/tag/v2.16.0
- GoReleaser v2.20.6 — https://github.com/goreleaser/goreleaser/releases/tag/v2.20.6
- Radix Dialog 1.3.6 and Recharts 3.11.3 — npm stable releases, pinned with React 19.3.1 in the lockfile.

`make bootstrap` installs the three pinned Go tools in `.tools/bin` after checking upstream SHA-256 checksums. `make lint` runs golangci-lint and Go vet. `make release-check` validates the GoReleaser configuration. A Linux amd64 snapshot build has been validated without publishing. Recharts displays observations collected in the current browser session and provides a tabular alternative.

CI additionally pins govulncheck v1.11.0 and Gitleaks v8.30.1. The envtest Linux archive checksum is pinned to the upstream release index in scripts/install-envtest-linux.sh.

The vulnerability scan identified reachable HTTP issues in golang.org/x/net v0.57.0. The dependency was raised to v0.64.0, the first release fixing the reported IDNA issue. Kubernetes and controller-runtime versions remain unchanged. govulncheck subsequently reported no reachable vulnerabilities. See https://pkg.go.dev/vuln/GO-2026-7051.
