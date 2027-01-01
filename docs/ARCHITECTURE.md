# Architecture — `kube-upgrade-preflight`

This document describes the architecture of `kube-upgrade-preflight` (`kubectl-upgrade-preflight`) across C4 Context, Container, and Pipeline views.

---

## C4 Level 1: System Context

```mermaid
flowchart LR
    subgraph Users["Operators & CI/CD"]
        SRE["Platform / SRE Engineer"]
        GHA["GitHub Actions / GitLab CI<br/>(PR & Release Gate)"]
        ARGO["ArgoCD PreSync Hook"]
    end

    PRE["kubectl-upgrade-preflight<br/>Read-Only Upgrade Gate"]

    subgraph Sources["Inspection Sources"]
        K8S["Live Kubernetes API<br/>(via kubectl)"]
        GIT["GitOps YAML Directory<br/>(gopkg.in/yaml.v3)"]
        SNAP["Air-Gapped Snapshot JSON"]
    end

    subgraph Sinks["Outputs & Verdict"]
        OUT["GO / HOLD / BLOCKED<br/>Terminal · Markdown · JSON · SARIF · GitHub Annotations"]
    end

    SRE --> PRE
    GHA --> PRE
    ARGO --> PRE
    PRE -->|"Read-only get / version"| K8S
    PRE -->|"Symlink-safe bounded walk"| GIT
    PRE -->|"Strict JSON decode"| SNAP
    PRE -->|"Exit 0 / 1 / 2"| OUT
```

---

## C4 Level 2: Three Collection Pipelines

```mermaid
flowchart TD
    CMD["cmd/kubectl-upgrade-preflight<br/>Fail-Fast Validation · TTY/NO_COLOR · Exit 0/1/2"]

    subgraph Modes["Collection Modes (Mutually Exclusive)"]
        LIVE["Live Mode (CollectLive)<br/>Per-resource kubectl get +<br/>last-applied-configuration inspection<br/>Fail-closed RBAC warnings"]
        GITOPS["GitOps Mode (ScanManifestDir)<br/>yaml.v3 multi-doc & List decoder<br/>Rejects symlinks · Skips Helm templates<br/>Checks APIs + static PDBs + single-replica"]
        OFFLINE["Offline Mode (LoadSnapshotFile)<br/>Strict DisallowUnknownFields decode<br/>(<=64 MiB cap)"]
    end

    SNAP["kube.Snapshot<br/>(ControlPlane, Nodes, Resources,<br/>PDBs, Addons, Warnings)"]
    CHK["internal/checker<br/>SKEW-01/02 · API-01/02 · PDB-01<br/>ADDON-01 · NODE-01 · DRAIN-01 · SCAN-01"]
    RND["internal/report<br/>Terminal · Markdown · JSON · SARIF · GitHub"]

    CMD --> LIVE
    CMD --> GITOPS
    CMD --> OFFLINE
    LIVE --> SNAP
    GITOPS --> SNAP
    OFFLINE --> SNAP
    SNAP --> CHK
    CHK --> RND
```

---

## C4 Level 3: Fail-Closed Evaluation Flow

```mermaid
sequenceDiagram
    participant CI as CI / SRE
    participant CLI as kubectl-upgrade-preflight
    participant COL as internal/kube
    participant CHK as internal/checker

    CI->>CLI: --target 1.32 --format github --fail-on-block
    CLI->>COL: CollectLive / ScanManifestDir / LoadSnapshotFile
    alt RBAC denied or unrendered Helm template encountered
        COL->>COL: Append CollectionWarning (never silently dropped)
    end
    COL-->>CLI: Snapshot
    CLI->>CHK: Run(snap, 1.32)
    CHK->>CHK: Emit SCAN-01 WARNING if CollectionWarnings > 0
    CHK->>CHK: Evaluate SKEW-01/02, API-01/02, PDB-01, ADDON-01, NODE-01, DRAIN-01
    CHK-->>CLI: PreflightReport (GO / HOLD / BLOCKED)
    CLI->>CLI: Flush & close --output file (0600)
    CLI-->>CI: Exit 2 if BLOCKED (--fail-on-block) or HOLD (--fail-on-hold)
```

---

## Architecture Notes

1. **Why `gopkg.in/yaml.v3`:** Naive line-by-line YAML scanners break on nested `metadata.labels.name`, block scalars containing `---`, flow mappings, and `kind: List` documents. `yaml.v3` is the sole external dependency, giving spec-compliant multi-document parsing while keeping the binary small and auditable.
2. **Live API Detection Realism:** The Kubernetes API server always serves its preferred stored version on `kubectl get` (never a removed `v1beta1` version). In live mode, `CollectLive` inspects `kubectl.kubernetes.io/last-applied-configuration` annotations to detect deprecated applied manifests; for comprehensive GitOps coverage, pair live scans with `--manifests` in CI (and run `helm template` for Helm charts).
3. **Fail-Closed RBAC Handling:** Any denied `kubectl` query emits a `SCAN-01` warning and downgrades the verdict to at least `HOLD`, ensuring missing RBAC permissions never produce a false `GO`.
