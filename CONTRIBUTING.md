# Contributing

## Development setup

Install the versions listed in [dependency verification](docs/dependencies.md). Run `make bootstrap`, `make lint`, `make test` and `make build` before submitting a change. Integration tests require envtest binaries with `KUBEBUILDER_ASSETS` set. Browser tests require Playwright Chromium.

## Changes

Changes to API types require `make manifests` and review of the generated CRDs in both locations. Include tests for failure paths and preserve data by default. Verify upstream dependency releases and the controller-runtime Kubernetes compatibility matrix before changing versions. Use conventional commit messages.

See [engineering rules](AGENTS.md), [operations](docs/operations.md) and the [Code of Conduct](CODE_OF_CONDUCT.md).

Use conventional commits. Include tests for failure paths and preserve data by default. Verify upstream dependency releases and the controller-runtime Kubernetes matrix before changing versions.
