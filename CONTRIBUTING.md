# Contributing to `kube-upgrade-preflight`

Thank you for contributing!

## Guidelines

1. Keep external dependencies minimal (currently only `gopkg.in/yaml.v3`).
2. Every new API deprecation rule or add-on baseline must cite upstream Kubernetes or controller release notes and include unit tests.
3. Never silently swallow collection or RBAC errors—always surface them via `CollectionWarnings`.

## Local Verification

```bash
make vet
make test
make build
./bin/kubectl-upgrade-preflight --demo --target 1.32
```
