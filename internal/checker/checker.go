package checker

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/kube"
)

type Severity string

const (
	SeverityBlocker Severity = "BLOCKER"
	SeverityWarning Severity = "WARNING"
	SeverityInfo    Severity = "INFO"
)

type Verdict string

const (
	VerdictGo      Verdict = "GO"
	VerdictHold    Verdict = "HOLD"
	VerdictBlocked Verdict = "BLOCKED"
)

const ReportSchemaVersion = "1.0"

type CheckFinding struct {
	ID            string   `json:"id"`
	Category      string   `json:"category"`
	Severity      Severity `json:"severity"`
	Title         string   `json:"title"`
	Detail        string   `json:"detail"`
	Remediation   string   `json:"remediation"`
	AffectedItems []string `json:"affectedItems,omitempty"`
}

type PreflightReport struct {
	SchemaVersion  string         `json:"schemaVersion"`
	ToolVersion    string         `json:"toolVersion"`
	GeneratedAt    string         `json:"generatedAt"`
	ClusterName    string         `json:"clusterName"`
	Source         string         `json:"source"`
	CurrentVersion string         `json:"currentVersion,omitempty"`
	TargetVersion  string         `json:"targetVersion"`
	Verdict        Verdict        `json:"verdict"`
	BlockerCount   int            `json:"blockerCount"`
	WarningCount   int            `json:"warningCount"`
	NodeCount      int            `json:"nodeCount"`
	ResourcesCount int            `json:"resourcesScanned"`
	Warnings       []string       `json:"collectionWarnings,omitempty"`
	Findings       []CheckFinding `json:"findings"`
}

// Run evaluates a Kubernetes Snapshot against a target minor version (e.g. 1.32).
func Run(snap *kube.Snapshot, target kube.SemVer, toolVersion string) PreflightReport {
	var findings []CheckFinding

	if len(snap.CollectionWarnings) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "SCAN-01",
			Category:      "Incomplete Scan / RBAC",
			Severity:      SeverityWarning,
			Title:         fmt.Sprintf("%d collection or parsing notice(s) occurred during preflight", len(snap.CollectionWarnings)),
			Detail:        "One or more cluster API calls or manifest files could not be fully inspected. Review affected notices before treating this audit as complete.",
			Remediation:   "Verify read-only RBAC permissions (see deploy/rbac-readonly.yaml) or render Helm templates via `helm template` before re-running.",
			AffectedItems: snap.CollectionWarnings,
		})
	}

	if snap.ControlPlaneVersion != "" {
		if cur, err := kube.ParseVersion(snap.ControlPlaneVersion); err == nil {
			if target.Major < cur.Major || (target.Major == cur.Major && target.Minor < cur.Minor) {
				findings = append(findings, CheckFinding{
					ID:          "SKEW-01",
					Category:    "Control Plane Skew",
					Severity:    SeverityBlocker,
					Title:       fmt.Sprintf("Control-plane downgrade requested (%s -> %s)", cur.MinorString(), target.MinorString()),
					Detail:      "Kubernetes does not support control-plane minor version downgrades.",
					Remediation: fmt.Sprintf("Specify a target version >= %s (next supported step: %d.%d).", cur.MinorString(), cur.Major, cur.Minor+1),
				})
			} else if target.Major == cur.Major && target.Minor-cur.Minor > 1 {
				steps := make([]string, 0, target.Minor-cur.Minor+1)
				for m := cur.Minor; m <= target.Minor; m++ {
					steps = append(steps, fmt.Sprintf("%d.%d", cur.Major, m))
				}
				findings = append(findings, CheckFinding{
					ID:          "SKEW-01",
					Category:    "Control Plane Skew",
					Severity:    SeverityBlocker,
					Title:       fmt.Sprintf("Multi-minor jump detected (%s -> %s)", cur.MinorString(), target.MinorString()),
					Detail:      fmt.Sprintf("Kubernetes prohibits skipping minor versions during control-plane upgrades. Jumping directly from %s to %s is unsupported.", cur.MinorString(), target.MinorString()),
					Remediation: fmt.Sprintf("Upgrade sequentially one minor version at a time (%s), rotating nodes and verifying add-ons at each step.", strings.Join(steps, " -> ")),
				})
			} else if target.Major == cur.Major && target.Minor == cur.Minor {
				findings = append(findings, CheckFinding{
					ID:          "SKEW-01",
					Category:    "Control Plane Skew",
					Severity:    SeverityInfo,
					Title:       fmt.Sprintf("Cluster is already on target minor %s", cur.MinorString()),
					Detail:      "No minor version control-plane jump required; audit reflects readiness against the current minor release.",
					Remediation: fmt.Sprintf("Pass --target %d.%d to audit readiness for the next minor upgrade.", cur.Major, cur.Minor+1),
				})
			}
		}
	}

	var blockedSkewNodes, warnSkewNodes, unhealthyNodes []string
	for _, n := range snap.Nodes {
		if !n.Ready || n.Unschedulable {
			state := "NotReady"
			if n.Ready && n.Unschedulable {
				state = "Cordoned"
			}
			unhealthyNodes = append(unhealthyNodes, fmt.Sprintf("%s (%s)", n.Name, state))
		}
		if kv, err := kube.ParseVersion(n.KubeletVersion); err == nil {
			if kv.Major > target.Major || (kv.Major == target.Major && kv.Minor > target.Minor) {
				blockedSkewNodes = append(blockedSkewNodes, fmt.Sprintf("%s (%s > target %s)", n.Name, kv.MinorString(), target.MinorString()))
			} else if target.Major == kv.Major && target.Minor-kv.Minor > 3 {
				blockedSkewNodes = append(blockedSkewNodes, fmt.Sprintf("%s (%s, %d minors behind)", n.Name, kv.MinorString(), target.Minor-kv.Minor))
			} else if target.Major == kv.Major && target.Minor-kv.Minor == 3 {
				warnSkewNodes = append(warnSkewNodes, fmt.Sprintf("%s (%s, 3 minors behind)", n.Name, kv.MinorString()))
			}
		}
	}
	if len(blockedSkewNodes) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "SKEW-02",
			Category:      "Kubelet Version Skew",
			Severity:      SeverityBlocker,
			Title:         fmt.Sprintf("%d worker node(s) violate Kubernetes kubelet skew policy for %s", len(blockedSkewNodes), target.MinorString()),
			Detail:        "Nodes running kubelets >3 minor versions behind (or newer than) the target control plane violate Kubernetes version skew policy.",
			Remediation:   "Rotate outdated node groups / Karpenter NodePools onto current AMIs (`kubectl get nodes -o wide`) before upgrading the control plane.",
			AffectedItems: blockedSkewNodes,
		})
	}
	if len(warnSkewNodes) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "SKEW-02",
			Category:      "Kubelet Version Skew",
			Severity:      SeverityWarning,
			Title:         fmt.Sprintf("%d worker node(s) are at the 3-minor kubelet skew boundary for %s", len(warnSkewNodes), target.MinorString()),
			Detail:        "Kubernetes >=1.28 supports up to 3 minor versions of kubelet skew, but managed control planes (EKS/GKE/AKS) recommend <=2 minor skew before upgrading.",
			Remediation:   "Rotate node groups onto current node AMIs ahead of the control-plane upgrade (`kubectl get nodes -o wide`).",
			AffectedItems: warnSkewNodes,
		})
	}
	if len(unhealthyNodes) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "NODE-01",
			Category:      "Node Health",
			Severity:      SeverityWarning,
			Title:         fmt.Sprintf("%d node(s) are NotReady or cordoned prior to upgrade", len(unhealthyNodes)),
			Detail:        "Unhealthy or cordoned nodes reduce surge headroom and can stall rolling node drains.",
			Remediation:   "Inspect with `kubectl describe node <name>` and resolve or replace unhealthy nodes before starting the upgrade window.",
			AffectedItems: unhealthyNodes,
		})
	}

	removedHits := map[string][]string{}
	deprecatedHits := map[string][]string{}
	ruleLookup := map[string]APIRule{}
	kindLookup := map[string]string{}

	for _, res := range snap.Resources {
		for _, rule := range KnownAPIRules {
			if res.APIVersion != rule.APIVersion {
				continue
			}
			if rule.Kind != "" && res.Kind != rule.Kind {
				continue
			}
			key := rule.APIVersion + "/" + res.Kind
			ruleLookup[key] = rule
			kindLookup[key] = res.Kind
			itemLabel := formatResourceRef(res)

			if !rule.RemovedIn.IsZero() && target.Compare(rule.RemovedIn) >= 0 {
				removedHits[key] = append(removedHits[key], itemLabel)
			} else if !rule.DeprecatedIn.IsZero() && target.Compare(rule.DeprecatedIn) >= 0 {
				deprecatedHits[key] = append(deprecatedHits[key], itemLabel)
			}
		}
	}

	for key, items := range removedHits {
		rule := ruleLookup[key]
		kindName := fallbackKind(kindLookup[key])
		findings = append(findings, CheckFinding{
			ID:            "API-01",
			Category:      "Removed Kubernetes API",
			Severity:      SeverityBlocker,
			Title:         fmt.Sprintf("Removed API `%s` (%s) removed in %s (%d object(s))", rule.APIVersion, kindName, rule.RemovedIn.MinorString(), len(items)),
			Detail:        rule.Notes,
			Remediation:   fmt.Sprintf("Migrate manifests and Helm releases to `%s` before upgrading to %s.", rule.Replacement, target.MinorString()),
			AffectedItems: items,
		})
	}
	for key, items := range deprecatedHits {
		rule := ruleLookup[key]
		kindName := fallbackKind(kindLookup[key])
		removalClause := "deprecated (no removal date scheduled)"
		if !rule.RemovedIn.IsZero() {
			removalClause = fmt.Sprintf("scheduled for removal in %s", rule.RemovedIn.MinorString())
		}
		findings = append(findings, CheckFinding{
			ID:            "API-02",
			Category:      "Deprecated Kubernetes API",
			Severity:      SeverityWarning,
			Title:         fmt.Sprintf("Deprecated API `%s` (%s) %s (%d object(s))", rule.APIVersion, kindName, removalClause, len(items)),
			Detail:        rule.Notes,
			Remediation:   fmt.Sprintf("Plan migration to `%s` during this upgrade cycle.", rule.Replacement),
			AffectedItems: items,
		})
	}

	var blockingPDBs []string
	for _, pdb := range snap.PDBs {
		if pdb.ExpectedPods > 0 && pdb.DisruptionsAllowed == 0 {
			reason := fmt.Sprintf("healthy=%d/%d, allowed=0", pdb.CurrentHealthy, pdb.ExpectedPods)
			if pdb.CurrentHealthy < pdb.ExpectedPods {
				reason += ", degraded"
			} else if pdb.MaxUnavailable == "0" || pdb.MinAvailable == "100%" {
				reason += ", strict-spec"
			}
			blockingPDBs = append(blockingPDBs, fmt.Sprintf("%s/%s (%s)", pdb.Namespace, pdb.Name, reason))
		}
	}
	if len(blockingPDBs) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "PDB-01",
			Category:      "Node Drain Deadlock",
			Severity:      SeverityBlocker,
			Title:         fmt.Sprintf("%d PodDisruptionBudget(s) allow 0 voluntary disruptions", len(blockingPDBs)),
			Detail:        "PDBs with `disruptionsAllowed: 0` (such as `minAvailable: 100%`, `maxUnavailable: 0`, 1-replica PDBs, or degraded workloads) will hang `kubectl drain` and stall rolling node upgrades indefinitely.",
			Remediation:   "Inspect with `kubectl get pdb -A`, adjust PDBs to allow >=1 disruption (`maxUnavailable: 1`), or set `unhealthyPodEvictionPolicy: AlwaysAllow` (K8s 1.31+).",
			AffectedItems: blockingPDBs,
		})
	}

	for _, addon := range snap.Addons {
		minVer, tracked := MinAddonVersion(addon.Name, target)
		if !tracked || addon.Version == "" {
			continue
		}
		curVer, err := kube.ParseVersion(addon.Version)
		if err != nil {
			continue
		}
		if curVer.Compare(minVer) < 0 {
			sev := SeverityWarning
			if addon.Name == "karpenter" && curVer.Major == 0 {
				sev = SeverityBlocker
			}
			findings = append(findings, CheckFinding{
				ID:       "ADDON-01",
				Category: "Add-on Compatibility",
				Severity: sev,
				Title:    fmt.Sprintf("Outdated %s controller (%s < recommended %s for K8s %s)", addon.Name, curVer.String(), minVer.String(), target.MinorString()),
				Detail:   fmt.Sprintf("Running image `%s` in namespace `%s` is below the recommended compatibility floor for Kubernetes %s.", addon.Image, addon.Namespace, target.MinorString()),
				Remediation: fmt.Sprintf("Upgrade %s to >= v%s (`helm list -n %s`) and validate CRDs before upgrading the cluster to %s.",
					addon.Name, minVer.String(), addon.Namespace, target.MinorString()),
				AffectedItems: []string{fmt.Sprintf("%s/%s (%s)", addon.Namespace, addon.Name, addon.Version)},
			})
		}
	}

	if len(snap.SingleReplicaProds) > 0 {
		findings = append(findings, CheckFinding{
			ID:            "DRAIN-01",
			Category:      "Workload Availability",
			Severity:      SeverityWarning,
			Title:         fmt.Sprintf("%d production workload(s) run with 1 replica", len(snap.SingleReplicaProds)),
			Detail:        "Single-replica Deployments and StatefulSets will experience brief downtime when their host node drains during rolling upgrades.",
			Remediation:   "Scale critical workloads (`kubectl scale deploy -n <ns> <name> --replicas=2`) with podAntiAffinity or topologySpreadConstraints before rotating nodes.",
			AffectedItems: snap.SingleReplicaProds,
		})
	}

	sort.Slice(findings, func(i, j int) bool {
		ri, rj := severityOrder(findings[i].Severity), severityOrder(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].ID != findings[j].ID {
			return findings[i].ID < findings[j].ID
		}
		return findings[i].Title < findings[j].Title
	})

	blockers, warnings := 0, 0
	for _, f := range findings {
		if f.Severity == SeverityBlocker {
			blockers++
		} else if f.Severity == SeverityWarning {
			warnings++
		}
	}

	verdict := VerdictGo
	if blockers > 0 {
		verdict = VerdictBlocked
	} else if warnings > 0 {
		verdict = VerdictHold
	}

	return PreflightReport{
		SchemaVersion:  ReportSchemaVersion,
		ToolVersion:    toolVersion,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		ClusterName:    snap.ClusterName,
		Source:         snap.Source,
		CurrentVersion: snap.ControlPlaneVersion,
		TargetVersion:  target.MinorString(),
		Verdict:        verdict,
		BlockerCount:   blockers,
		WarningCount:   warnings,
		NodeCount:      len(snap.Nodes),
		ResourcesCount: len(snap.Resources),
		Warnings:       snap.CollectionWarnings,
		Findings:       findings,
	}
}

func severityOrder(s Severity) int {
	switch s {
	case SeverityBlocker:
		return 0
	case SeverityWarning:
		return 1
	default:
		return 2
	}
}

func fallbackKind(k string) string {
	if strings.TrimSpace(k) == "" {
		return "Any Kind"
	}
	return k
}

func formatResourceRef(r kube.ResourceRef) string {
	base := r.Name
	if r.Namespace != "" {
		base = r.Namespace + "/" + r.Name
	}
	if r.SourceFile != "" {
		return fmt.Sprintf("%s [%s]", base, r.SourceFile)
	}
	return base
}
