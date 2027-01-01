# Changelog

## [0.2.0] - 2026-12-11

### Added
- Spec-compliant multi-document YAML & `kind: List` scanning via `gopkg.in/yaml.v3` (also detects static `maxUnavailable: 0` / `minAvailable: 100%` PDBs and single-replica workloads in GitOps repos).
- Live `kubectl.kubernetes.io/last-applied-configuration` inspection and per-resource queries with fail-closed `SCAN-01` warnings on RBAC/API errors.
- Expanded K8s 1.22–1.34 API matrix (16 rules) and EKS/GKE/AKS add-on coverage (`aws-vpc-cni`, `aws-ebs-csi-driver`, `aws-load-balancer-controller`, AKS ingress-nginx).
- SARIF v2.1.0 (`--format sarif`), GitHub Actions annotations (`--format github`), `--fail-on-hold`, `--export-snapshot`, `-t`/`-f`/`-o` shorthands, and `NO_COLOR`/TTY auto-detection.
- C4 architecture diagrams ([docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)), least-privilege RBAC ([deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml)), `SECURITY.md`, `CONTRIBUTING.md`, full Apache 2.0 `LICENSE`, and comprehensive tests across all packages.

### Fixed
- Corrected `v1 Endpoints` rule (deprecated in 1.33 with no scheduled removal date; no longer falsely blocks on 1.36).
- Aligned `SKEW-02` with official K8s >=1.28 3-minor kubelet skew policy, added downgrade/no-op detection in `SKEW-01`, and printed full sequential upgrade steps.
- Fixed wildcard `API-01`/`API-02` titles to show concrete Kind instead of `Any Kind`, deduplicated add-on controller findings, fixed `spec.replicas == nil`, and switched non-prod namespace matching to word boundaries.
- Added symlink rejection, size/depth caps, output sanitization, explicit file flush/close before exit code `2`, and removed stray root artifact `preflight-1.32.md`.

## [0.1.0] - 2026-12-11
- Initial release with live, snapshot, GitOps manifest, and demo preflight modes.
