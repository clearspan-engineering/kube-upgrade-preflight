# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :---: |
| `0.2.x` | Yes |
| `< 0.2.0` | No |

## Security Guarantees

- **Strictly Read-Only:** Never modifies Kubernetes objects or requests `Secrets` / `ConfigMaps` (see [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml)).
- **Fail-Closed RBAC:** Denied `kubectl` queries emit `SCAN-01` warnings and prevent false `GO` verdicts.
- **Symlink & DoS Protections:** `--manifests` rejects symlinks, enforces max directory depth (16), file count (2,000), per-file size (10 MiB), and total scan size (64 MiB). Snapshot JSON & `kubectl` outputs are capped at 64 MiB.
- **Output Sanitization:** Untrusted YAML/cluster strings are stripped of ANSI escapes and Markdown backticks before rendering.

## Reporting a Vulnerability

Please email **james.greene@clearspanengineering.com** with `[SECURITY] kube-upgrade-preflight` in the subject line. Do not open public issues for undisclosed vulnerabilities.
