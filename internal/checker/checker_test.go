package checker

import (
	"strings"
	"testing"

	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/kube"
)

func TestRunDemoUpgradeBlocked(t *testing.T) {
	snap := kube.DemoSnapshot()
	target, err := kube.ParseVersion("1.32")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}

	rep := Run(snap, target, "0.2.0-test")
	if rep.SchemaVersion != ReportSchemaVersion {
		t.Fatalf("expected schemaVersion %q, got %q", ReportSchemaVersion, rep.SchemaVersion)
	}
	if rep.Verdict != VerdictBlocked {
		t.Fatalf("expected BLOCKED verdict for demo snapshot, got %s", rep.Verdict)
	}
	if rep.BlockerCount < 4 {
		t.Errorf("expected at least 4 blockers in demo fixture, got %d", rep.BlockerCount)
	}

	expected := map[string]bool{
		"SKEW-01":  false,
		"SKEW-02":  false,
		"API-01":   false,
		"PDB-01":   false,
		"ADDON-01": false,
		"NODE-01":  false,
		"DRAIN-01": false,
	}
	for _, f := range rep.Findings {
		if _, ok := expected[f.ID]; ok {
			expected[f.ID] = true
		}
		if f.ID == "API-01" && strings.Contains(f.Title, "Any Kind") {
			t.Errorf("wildcard API rule title should show concrete Kind, got %q", f.Title)
		}
	}
	for id, found := range expected {
		if !found {
			t.Errorf("expected finding %s to fire on demo fixture", id)
		}
	}
}

func TestRunCleanClusterGetsGoVerdict(t *testing.T) {
	snap := &kube.Snapshot{
		ClusterName:         "prod-clean",
		Source:              "test",
		ControlPlaneVersion: "v1.31.4",
		Nodes: []kube.NodeInfo{
			{Name: "n-1", KubeletVersion: "v1.31.4", Ready: true},
			{Name: "n-2", KubeletVersion: "v1.31.4", Ready: true},
		},
		PDBs: []kube.PDBStatus{
			{Namespace: "prod", Name: "api-pdb", ExpectedPods: 3, CurrentHealthy: 3, DisruptionsAllowed: 1},
		},
		Addons: []kube.AddonController{
			{Name: "cilium", Namespace: "kube-system", Image: "quay.io/cilium/cilium:v1.16.6", Version: "v1.16.6"},
			{Name: "karpenter", Namespace: "karpenter", Image: "public.ecr.aws/karpenter/controller:v1.1.1", Version: "v1.1.1"},
		},
	}

	target, _ := kube.ParseVersion("1.32")
	rep := Run(snap, target, "0.2.0-test")
	if rep.Verdict != VerdictGo {
		t.Fatalf("expected GO verdict for clean cluster, got %s (%d blockers, %d warnings)", rep.Verdict, rep.BlockerCount, rep.WarningCount)
	}
}

func TestEdgeCasesSkewEndpointsAndFailClosed(t *testing.T) {
	warnSnap := &kube.Snapshot{
		ClusterName:        "rbac-limited",
		Source:             "live",
		CollectionWarnings: []string{"forbidden: pdb"},
	}
	t132, _ := kube.ParseVersion("1.32")
	warnRep := Run(warnSnap, t132, "0.2.0-test")
	if warnRep.Verdict != VerdictHold {
		t.Fatalf("expected HOLD on CollectionWarnings, got %s", warnRep.Verdict)
	}

	epSnap := &kube.Snapshot{
		ClusterName: "ep-test",
		Source:      "manifests",
		Resources:   []kube.ResourceRef{{APIVersion: "v1", Kind: "Endpoints", Name: "legacy-ep", Namespace: "prod"}},
	}
	t136, _ := kube.ParseVersion("1.36")
	epRep := Run(epSnap, t136, "0.2.0-test")
	if epRep.Verdict != VerdictHold || epRep.BlockerCount != 0 {
		t.Fatalf("v1 Endpoints must be WARNING only even on 1.36, got verdict=%s blockers=%d", epRep.Verdict, epRep.BlockerCount)
	}

	skewSnap := &kube.Snapshot{
		ClusterName:         "skew-test",
		Source:              "test",
		ControlPlaneVersion: "v1.32.0",
		Nodes: []kube.NodeInfo{
			{Name: "too-new", KubeletVersion: "v1.32.0", Ready: true},
			{Name: "boundary-3", KubeletVersion: "v1.28.0", Ready: true},
		},
	}
	t131, _ := kube.ParseVersion("1.31")
	skewRep := Run(skewSnap, t131, "0.2.0-test")
	if skewRep.Verdict != VerdictBlocked || skewRep.BlockerCount < 2 {
		t.Fatalf("expected downgrade + kubelet>target blockers, got %+v", skewRep)
	}
}
