package kube

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseVersionAndCompare(t *testing.T) {
	v1, err := ParseVersion("v1.31.4-eks-a1b2c3")
	if err != nil || v1.Major != 1 || v1.Minor != 31 || v1.Patch != 4 || v1.PreRelease != "" {
		t.Fatalf("unexpected parse for eks version: %+v err=%v", v1, err)
	}

	rc, err := ParseVersion("v1.16.0-rc.1")
	ga, _ := ParseVersion("v1.16.0")
	if err != nil || rc.Compare(ga) >= 0 {
		t.Fatalf("expected prerelease %+v < GA %+v", rc, ga)
	}

	invalid := []string{"", "1", "1.-5", "1.2.3.4", "v1.32.", "abc"}
	for _, raw := range invalid {
		if _, err := ParseVersion(raw); err == nil {
			t.Errorf("ParseVersion(%q) expected error, got nil", raw)
		}
	}
}

func TestScanManifestDirYAMLv3EdgeCasesAndSecurity(t *testing.T) {
	dir := t.TempDir()

	manifest := `apiVersion: flowcontrol.apiserver.k8s.io/v1beta3
kind: FlowSchema
metadata:
  labels:
    name: wrong-label-name
  name: custom-ai-agents
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: diff-script
  namespace: prod
data:
  patch.txt: |
    --- a/file
    +++ b/file
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: deadlock-pdb
  namespace: payments
spec:
  maxUnavailable: 0
---
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: []
---
apiVersion: v1
kind: List
items:
  - apiVersion: policy/v1beta1
    kind: PodDisruptionBudget
    metadata:
      name: legacy-list-pdb
      namespace: billing
`
	if err := os.WriteFile(filepath.Join(dir, "manifests.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	helm := `{{- if semverCompare ">=1.25-0" .Capabilities.KubeVersion.GitVersion }}
apiVersion: policy/v1
{{- else }}
apiVersion: policy/v1beta1
{{- end }}
kind: PodDisruptionBudget
metadata:
  name: {{ include "chart.fullname" . }}
`
	if err := os.WriteFile(filepath.Join(dir, "helm-pdb.yaml"), []byte(helm), 0o600); err != nil {
		t.Fatal(err)
	}

	outside := filepath.Join(t.TempDir(), "secret.yaml")
	_ = os.WriteFile(outside, []byte("apiVersion: policy/v1beta1\nkind: PodDisruptionBudget\nmetadata:\n  name: leaked\n"), 0o600)
	_ = os.Symlink(outside, filepath.Join(dir, "evil-link.yaml"))

	snap, err := ScanManifestDir(dir)
	if err != nil {
		t.Fatalf("ScanManifestDir error: %v", err)
	}

	var foundFlowSchema, foundListPDB bool
	for _, r := range snap.Resources {
		if r.APIVersion == "flowcontrol.apiserver.k8s.io/v1beta3" && r.Kind == "FlowSchema" {
			foundFlowSchema = true
			if r.Name != "custom-ai-agents" {
				t.Errorf("labels.name hijacked metadata.name: got %q", r.Name)
			}
		}
		if r.APIVersion == "policy/v1beta1" && r.Name == "legacy-list-pdb" {
			foundListPDB = true
		}
		if r.Name == "leaked" {
			t.Errorf("symlink file outside root should not have been read")
		}
		if strings.HasPrefix(r.APIVersion, "kustomize.config.k8s.io/") {
			t.Errorf("Kustomization should not be scanned as a Kubernetes API object")
		}
	}
	if !foundFlowSchema || !foundListPDB {
		t.Fatalf("expected FlowSchema (%v) and List-embedded legacy PDB (%v)", foundFlowSchema, foundListPDB)
	}
	if len(snap.PDBs) != 1 || snap.PDBs[0].Name != "deadlock-pdb" {
		t.Errorf("expected static maxUnavailable=0 PDB to be captured, got %+v", snap.PDBs)
	}
	if len(snap.CollectionWarnings) < 2 {
		t.Errorf("expected warnings for skipped Helm template and symlink, got %v", snap.CollectionWarnings)
	}
}

func TestCollectLiveRBACFailClosedAndLastApplied(t *testing.T) {
	orig := kubectlRunner
	t.Cleanup(func() { kubectlRunner = orig })

	kubectlRunner = func(ctx context.Context, binary string, args []string) ([]byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, "current-context"):
			return []byte("eks-prod\n"), nil
		case strings.Contains(joined, "version -o json"):
			return []byte(`{"serverVersion":{"gitVersion":"v1.31.4-eks-1234"}}`), nil
		case strings.Contains(joined, "get nodes"):
			return []byte(`{"items":[{"metadata":{"name":"n1"},"status":{"nodeInfo":{"kubeletVersion":"v1.31.4"},"conditions":[{"type":"Ready","status":"True"}]}}]}`), nil
		case strings.Contains(joined, "get pdb"):
			return nil, errors.New("forbidden: cannot list poddisruptionbudgets")
		case strings.Contains(joined, "get deployments"):
			return []byte(`{"items":[{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"argocd-server","namespace":"argocd"},"spec":{"replicas":2,"template":{"spec":{"containers":[{"image":"quay.io/argoproj/argocd:v2.11.0"}]}}}},{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"argocd-repo-server","namespace":"argocd"},"spec":{"replicas":2,"template":{"spec":{"containers":[{"image":"quay.io/argoproj/argocd:v2.11.0"}]}}}},{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"solo-api","namespace":"backstage"},"spec":{"template":{"spec":{"containers":[{"image":"app:1.0"}]}}}}]}`), nil
		case strings.Contains(joined, "get ingresses"):
			return []byte(`{"items":[{"apiVersion":"networking.k8s.io/v1","kind":"Ingress","metadata":{"name":"legacy-ing","namespace":"prod","annotations":{"kubectl.kubernetes.io/last-applied-configuration":"{\"apiVersion\":\"networking.k8s.io/v1beta1\",\"kind\":\"Ingress\"}"}}}]}`), nil
		default:
			return []byte(`{"items":[]}`), nil
		}
	}

	snap, err := CollectLive(context.Background(), CollectOptions{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("CollectLive err: %v", err)
	}
	if len(snap.CollectionWarnings) == 0 {
		t.Fatalf("expected CollectionWarning when PDB RBAC failed")
	}
	if len(snap.Addons) != 1 || snap.Addons[0].Name != "argocd" {
		t.Errorf("expected deduplicated single argocd addon entry, got %+v", snap.Addons)
	}
	if len(snap.SingleReplicaProds) != 1 || snap.SingleReplicaProds[0] != "backstage/solo-api" {
		t.Errorf("expected nil-replicas Deployment in prod 'backstage' namespace to be detected, got %v", snap.SingleReplicaProds)
	}
	foundLastApplied := false
	for _, r := range snap.Resources {
		if r.Name == "legacy-ing" && r.APIVersion == "networking.k8s.io/v1beta1" {
			foundLastApplied = true
		}
	}
	if !foundLastApplied {
		t.Errorf("expected last-applied-configuration apiVersion networking.k8s.io/v1beta1 to be extracted")
	}
}

func TestSaveAndLoadSnapshotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snap.json")
	demo := DemoSnapshot()
	if err := SaveSnapshotFile(path, demo); err != nil {
		t.Fatalf("SaveSnapshotFile err: %v", err)
	}
	loaded, err := LoadSnapshotFile(path)
	if err != nil {
		t.Fatalf("LoadSnapshotFile err: %v", err)
	}
	if loaded.ControlPlaneVersion != demo.ControlPlaneVersion || len(loaded.Nodes) != len(demo.Nodes) {
		t.Fatalf("snapshot mismatch after roundtrip")
	}
}
