# kube-upgrade-preflight (`kubectl-upgrade-preflight`)

[![CI](https://github.com/clearspan-engineering/kube-upgrade-preflight/actions/workflows/ci.yml/badge.svg)](https://github.com/clearspan-engineering/kube-upgrade-preflight/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)

> **Read-only Kubernetes upgrade preflight scanner & GitOps CI gate.**  
> Audits live clusters (`kubectl`), air-gapped JSON snapshots, and GitOps YAML directories (`gopkg.in/yaml.v3`) to emit an executive **`GO` / `HOLD` / `BLOCKED`** upgrade verdict before you touch a control plane.

Built and maintained by **Clearspan Engineering** ([clearspanengineering.com](https://clearspanengineering.com)).

---

## System Context (C4 Level 1)

```mermaid
flowchart LR
    Operator["Platform / SRE Engineer<br/>or GitHub Actions / ArgoCD"]
    CLI["kubectl-upgrade-preflight<br/>(Read-Only Go Binary)"]
    K8S["Live Cluster API<br/>(kubectl + last-applied)"]
    GIT["GitOps YAML Directory<br/>(yaml.v3 multi-doc)"]
    OUT["GO / HOLD / BLOCKED<br/>Terminal · MD · JSON · SARIF · GH"]

    Operator --> CLI
    CLI -->|"Read-only get / version"| K8S
    CLI -->|"Symlink-safe scan"| GIT
    CLI -->|"Exit 0 / 1 / 2"| OUT
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for C4 Level 2/3 diagrams and fail-closed RBAC flow.

---

## Checks Performed

| Check ID | Scope | Severity | What It Catches |
| :--- | :--- | :--- | :--- |
| `SKEW-01` | Live / Snapshot | `BLOCKER` / `INFO` | Multi-minor jumps (`1.30 -> 1.32`), unsupported downgrades (`1.32 -> 1.31`), or no-op targets |
| `SKEW-02` | Live / Snapshot | `BLOCKER` / `WARNING` | Kubelets `>3` minors behind or newer than target (`BLOCKER`); exactly `3` minors behind (`WARNING`) |
| `API-01` | Manifests / Live (`last-applied`) | `BLOCKER` | 15 removed K8s 1.22–1.34 APIs (`flowcontrol/v1beta3`, `policy/v1beta1` PDB/PSP, `batch/v1beta1` CronJob, `autoscaling/v2beta2`, `networking/v1beta1`, `apiextensions/v1beta1` CRD, webhooks, DRA `v1alpha2`) |
| `API-02` | Manifests / Live (`last-applied`) | `WARNING` | Deprecated APIs (`ValidatingAdmissionPolicy`/`Binding v1beta1`, `v1 Endpoints` on 1.33+) |
| `PDB-01` | Live / Manifests / Snapshot | `BLOCKER` | Drain-deadlocking `PodDisruptionBudget`s (`disruptionsAllowed: 0`, `maxUnavailable: 0`, `minAvailable: 100%`) |
| `ADDON-01` | Live / Manifests / Snapshot | `BLOCKER` / `WARNING` | Outdated Cilium, Karpenter (`v0.x` = `BLOCKER`), ArgoCD, cert-manager, ingress-nginx (incl. AKS), CoreDNS, AWS VPC CNI, EBS CSI, AWS LBC |
| `NODE-01` | Live / Snapshot | `WARNING` | `NotReady` or cordoned nodes prior to upgrade |
| `DRAIN-01` | Live / Manifests / Snapshot | `WARNING` | Single-replica production Deployments & StatefulSets (handles omitted `spec.replicas`) |
| `SCAN-01` | Live / Manifests | `WARNING` | Fail-closed notice when RBAC denies a resource query or unrendered Helm templates are skipped |

---

## Quickstart

### 1. Build or Install

```bash
make build
# Or via Go 1.24+:
go install github.com/clearspan-engineering/kube-upgrade-preflight/cmd/kubectl-upgrade-preflight@latest
# Optional kubectl plugin install:
make install PREFIX=/usr/local
```

### 2. Try Instant Demo Mode

```bash
./bin/kubectl-upgrade-preflight --demo --target 1.32
./bin/kubectl-upgrade-preflight --demo --target 1.32 --format markdown --output preflight.md
```

### 3. Scan a Live Cluster or Export an Air-Gapped Snapshot

Apply [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml) for least-privilege read-only access (zero `Secrets` or `ConfigMaps`).

```bash
./bin/kubectl-upgrade-preflight --target 1.32
./bin/kubectl-upgrade-preflight --context prod-eks --target 1.32 --export-snapshot prod-snap.json
./bin/kubectl-upgrade-preflight --snapshot prod-snap.json --target 1.33 --format sarif --output preflight.sarif
```

### 4. GitHub Actions CI Gate (GitOps YAML)

> **Helm Charts:** Render templates first (`helm template ./chart > rendered.yaml`) so version-guarded charts are evaluated against actual rendered output.

```yaml
- name: Kubernetes 1.32 Upgrade Preflight Gate
  run: |
    kubectl-upgrade-preflight \
      --manifests ./k8s \
      --target 1.32 \
      --format github \
      --fail-on-block
```

---

## CLI Reference

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--demo` | `false` | Run against built-in EKS 1.30 -> 1.32 fixture |
| `--manifests <dir>` | `""` | Scan GitOps YAML directory (symlink-safe, capped at 10 MiB/file, 64 MiB total) |
| `--snapshot <file>` | `""` | Analyze offline Snapshot JSON (strict decode, capped at 64 MiB) |
| `--export-snapshot <file>` | `""` | Save collected Snapshot JSON (mode `0600`) for air-gapped handoff |
| `--target`, `-t` | `1.32` | Target Kubernetes minor version |
| `--format`, `-f` | `terminal` | `terminal` \| `markdown` \| `json` \| `sarif` \| `github` |
| `--output`, `-o` | stdout | Write report to file (mode `0600`, flushed before exit) |
| `--fail-on-block` | `false` | Exit `2` if verdict is `BLOCKED` |
| `--fail-on-hold` | `false` | Exit `2` if verdict is `HOLD` or `BLOCKED` |
| `--context` / `--kubeconfig` | active | Live `kubectl` context/config |
| `--no-color` | auto | Disable ANSI colors (honors `NO_COLOR`, `TERM=dumb`, non-TTY) |
| `--timeout <sec>` | `30` | Timeout in seconds for live `kubectl` queries |
| `--version` | `false` | Print version and exit |

**Exit Codes:** `0` = Pass · `1` = Invalid flags / collection / I/O error · `2` = Upgrade gate failed.

---

## Security & Governance

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — C4 L1–L3 diagrams & fail-closed pipeline
- [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml) — Least-privilege Kubernetes `ClusterRole`
- [SECURITY.md](SECURITY.md) — Vulnerability disclosure & parser security limits
- [CONTRIBUTING.md](CONTRIBUTING.md) — Development & PR guidelines
- [CHANGELOG.md](CHANGELOG.md) — Release history
- [LICENSE](LICENSE) — Apache License 2.0

---

### Maintained by [Clearspan Engineering](https://clearspanengineering.com)

Free to self-host under Apache License 2.0 with zero vendor lock-in. Need zero-downtime GKE/EKS/AKS upgrade engineering, CI/CD policy gates, or ongoing platform stewardship? Contact James Greene at [james.greene@clearspanengineering.com](mailto:james.greene@clearspanengineering.com).
