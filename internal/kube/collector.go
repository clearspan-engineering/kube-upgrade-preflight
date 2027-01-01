package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	MaxManifestFileBytes  = 10 << 20 // 10 MiB per YAML file
	MaxManifestTotalBytes = 64 << 20 // 64 MiB total across repo scan
	MaxManifestFiles      = 2000
	MaxManifestDepth      = 16
	MaxSnapshotBytes      = 64 << 20 // 64 MiB for snapshot JSON / kubectl output
)

type CollectOptions struct {
	Context    string
	Kubeconfig string
	Timeout    time.Duration
}

var kubectlRunner = runKubectlExec

// ScanManifestDir recursively parses YAML manifests in a GitOps repo directory using gopkg.in/yaml.v3
// with strict symlink, depth, file count, and byte-size protections.
func ScanManifestDir(dir string) (*Snapshot, error) {
	absRoot, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve manifests dir %q: %w", dir, err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, fmt.Errorf("stat manifests dir %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("manifests path %q is not a directory", dir)
	}

	snap := &Snapshot{
		ClusterName: filepath.Base(absRoot),
		Source:      "manifests",
	}

	var (
		totalBytes int64
		fileCount  int
		helmFiles  int
	)

	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Skipped symlink %q during manifest scan for security.", relOrBase(absRoot, path)))
			return nil
		}

		rel, _ := filepath.Rel(absRoot, path)
		depth := 0
		if rel != "." && rel != "" {
			depth = strings.Count(rel, string(os.PathSeparator)) + 1
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".terraform" {
				return filepath.SkipDir
			}
			if depth > MaxManifestDepth {
				snap.CollectionWarnings = append(snap.CollectionWarnings,
					fmt.Sprintf("Skipped directory %q exceeding max depth (%d).", rel, MaxManifestDepth))
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}

		fileCount++
		if fileCount > MaxManifestFiles {
			return fmt.Errorf("manifest directory exceeds max file limit (%d)", MaxManifestFiles)
		}

		fInfo, statErr := d.Info()
		if statErr != nil {
			return statErr
		}
		if !fInfo.Mode().IsRegular() {
			return nil
		}
		if fInfo.Size() > MaxManifestFileBytes {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Skipped %q: exceeds per-file limit (%d MiB).", rel, MaxManifestFileBytes/(1<<20)))
			return nil
		}
		totalBytes += fInfo.Size()
		if totalBytes > MaxManifestTotalBytes {
			return fmt.Errorf("manifest directory exceeds total scan size limit (%d MiB)", MaxManifestTotalBytes/(1<<20))
		}

		f, openErr := os.Open(path)
		if openErr != nil {
			return openErr
		}
		data, readErr := io.ReadAll(io.LimitReader(f, MaxManifestFileBytes+1))
		_ = f.Close()
		if readErr != nil {
			return readErr
		}
		if int64(len(data)) > MaxManifestFileBytes {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Skipped %q: exceeded per-file byte cap while reading.", rel))
			return nil
		}

		if looksLikeHelmTemplate(data) {
			helmFiles++
			return nil
		}

		displayPath := relOrBase(absRoot, path)
		parseYAMLDocumentsIntoSnapshot(data, displayPath, snap)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan manifests %q: %w", dir, err)
	}
	if helmFiles > 0 {
		snap.CollectionWarnings = append(snap.CollectionWarnings,
			fmt.Sprintf("Skipped %d unrendered Helm template file(s). Render charts with `helm template` before scanning to audit exact output APIs.", helmFiles))
	}
	return snap, nil
}

func relOrBase(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && r != "" {
		return r
	}
	return filepath.Base(path)
}

func looksLikeHelmTemplate(data []byte) bool {
	return bytes.Contains(data, []byte("{{")) && bytes.Contains(data, []byte("}}"))
}

type k8sYAMLDoc struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
	Items []k8sYAMLDoc `yaml:"items"`
	Spec  struct {
		Replicas       *int32 `yaml:"replicas"`
		MinAvailable   any    `yaml:"minAvailable"`
		MaxUnavailable any    `yaml:"maxUnavailable"`
		Template       struct {
			Spec struct {
				Containers []struct {
					Image string `yaml:"image"`
				} `yaml:"containers"`
			} `yaml:"spec"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

func parseYAMLDocumentsIntoSnapshot(data []byte, sourceFile string, snap *Snapshot) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	addonSeen := map[string]bool{}
	for _, existing := range snap.Addons {
		addonSeen[existing.Namespace+"/"+existing.Name+":"+existing.Version] = true
	}

	for {
		var doc k8sYAMLDoc
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Could not parse YAML document in %q: %v", sourceFile, err))
			break
		}
		ingestYAMLDoc(doc, sourceFile, snap, addonSeen)
	}
}

func ingestYAMLDoc(doc k8sYAMLDoc, sourceFile string, snap *Snapshot, addonSeen map[string]bool) {
	if doc.Kind == "List" && len(doc.Items) > 0 {
		for _, item := range doc.Items {
			ingestYAMLDoc(item, sourceFile, snap, addonSeen)
		}
		return
	}
	if doc.APIVersion == "" || doc.Kind == "" {
		return
	}
	if strings.HasPrefix(doc.APIVersion, "kustomize.config.k8s.io/") {
		return
	}

	name := doc.Metadata.Name
	if name == "" {
		name = filepath.Base(sourceFile)
	}
	snap.Resources = append(snap.Resources, ResourceRef{
		APIVersion: doc.APIVersion,
		Kind:       doc.Kind,
		Namespace:  doc.Metadata.Namespace,
		Name:       name,
		SourceFile: sourceFile,
	})

	if doc.Kind == "PodDisruptionBudget" {
		minStr := fmt.Sprint(doc.Spec.MinAvailable)
		maxStr := fmt.Sprint(doc.Spec.MaxUnavailable)
		if doc.Spec.MinAvailable == nil {
			minStr = ""
		}
		if doc.Spec.MaxUnavailable == nil {
			maxStr = ""
		}
		if maxStr == "0" || maxStr == "0%" || minStr == "100%" {
			ns := doc.Metadata.Namespace
			if ns == "" {
				ns = "default"
			}
			snap.PDBs = append(snap.PDBs, PDBStatus{
				Namespace:          ns,
				Name:               name,
				ExpectedPods:       1,
				CurrentHealthy:     1,
				DisruptionsAllowed: 0,
				MinAvailable:       minStr,
				MaxUnavailable:     maxStr,
			})
		}
	}

	if doc.Kind == "Deployment" || doc.Kind == "StatefulSet" {
		replicas := int32(1)
		if doc.Spec.Replicas != nil {
			replicas = *doc.Spec.Replicas
		}
		ns := doc.Metadata.Namespace
		if ns == "" {
			ns = "default"
		}
		if replicas == 1 && !isSystemOrNonProd(ns) {
			label := ns + "/" + name
			if doc.Kind == "StatefulSet" {
				label = "sts/" + label
			}
			snap.SingleReplicaProds = append(snap.SingleReplicaProds, label)
		}
		for _, c := range doc.Spec.Template.Spec.Containers {
			if addon, ok := detectAddon(ns, c.Image); ok {
				key := addon.Namespace + "/" + addon.Name + ":" + addon.Version
				if !addonSeen[key] {
					addonSeen[key] = true
					snap.Addons = append(snap.Addons, addon)
				}
			}
		}
	}
}

func LoadSnapshotFile(path string) (*Snapshot, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat snapshot %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("snapshot %q is not a regular file", path)
	}
	if info.Size() > MaxSnapshotBytes {
		return nil, fmt.Errorf("snapshot %q exceeds maximum size (%d MiB)", path, MaxSnapshotBytes/(1<<20))
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open snapshot %q: %w", path, err)
	}
	defer f.Close()

	dec := json.NewDecoder(io.LimitReader(f, MaxSnapshotBytes))
	dec.DisallowUnknownFields()
	var snap Snapshot
	if err := dec.Decode(&snap); err != nil {
		return nil, fmt.Errorf("parse snapshot JSON %q: %w", path, err)
	}
	snap.Source = "snapshot"
	if snap.ClusterName == "" {
		snap.ClusterName = filepath.Base(path)
	}
	return &snap, nil
}

func SaveSnapshotFile(path string, snap *Snapshot) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	encErr := enc.Encode(snap)
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

func CollectLive(ctx context.Context, opts CollectOptions) (*Snapshot, error) {
	if strings.HasPrefix(opts.Context, "-") {
		return nil, fmt.Errorf("invalid --context %q: must not start with '-'", opts.Context)
	}
	if strings.HasPrefix(opts.Kubeconfig, "-") {
		return nil, fmt.Errorf("invalid --kubeconfig %q: must not start with '-'", opts.Kubeconfig)
	}

	kubectlPath := "kubectl"
	if kubectlRunner == nil {
		kubectlRunner = runKubectlExec
	}
	if isDefaultRunner() {
		resolved, err := exec.LookPath("kubectl")
		if err != nil {
			return nil, fmt.Errorf("kubectl not found in PATH (use --demo, --manifests, or --snapshot): %w", err)
		}
		kubectlPath = resolved
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var base []string
	if opts.Kubeconfig != "" {
		base = append(base, "--kubeconfig="+opts.Kubeconfig)
	}
	if opts.Context != "" {
		base = append(base, "--context="+opts.Context)
	}
	buildArgs := func(extra ...string) []string {
		out := make([]string, 0, len(base)+len(extra))
		out = append(out, base...)
		out = append(out, extra...)
		return out
	}

	clusterName := opts.Context
	if clusterName == "" {
		if out, err := kubectlRunner(runCtx, kubectlPath, buildArgs("config", "current-context")); err == nil {
			clusterName = strings.TrimSpace(string(out))
		}
	}
	if clusterName == "" {
		clusterName = "current-cluster"
	}

	snap := &Snapshot{
		ClusterName: clusterName,
		Source:      "live",
	}

	if verOut, err := kubectlRunner(runCtx, kubectlPath, buildArgs("version", "-o", "json")); err == nil {
		var verDoc struct {
			ServerVersion struct {
				GitVersion string `json:"gitVersion"`
			} `json:"serverVersion"`
		}
		if json.Unmarshal(verOut, &verDoc) == nil && verDoc.ServerVersion.GitVersion != "" {
			snap.ControlPlaneVersion = verDoc.ServerVersion.GitVersion
		} else {
			snap.CollectionWarnings = append(snap.CollectionWarnings, "Unable to parse control-plane version from `kubectl version -o json`.")
		}
	} else {
		snap.CollectionWarnings = append(snap.CollectionWarnings,
			fmt.Sprintf("Failed to read control-plane version (`kubectl version -o json`): %v", err))
	}

	nodeOut, err := kubectlRunner(runCtx, kubectlPath, buildArgs("get", "nodes", "-o", "json"))
	if err != nil {
		return nil, fmt.Errorf("collect nodes: %w", err)
	}
	var nodeList struct {
		Items []struct {
			Metadata struct{ Name string `json:"name"` } `json:"metadata"`
			Spec     struct{ Unschedulable bool `json:"unschedulable"` } `json:"spec"`
			Status   struct {
				NodeInfo   struct{ KubeletVersion string `json:"kubeletVersion"` } `json:"nodeInfo"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(nodeOut, &nodeList); err != nil {
		return nil, fmt.Errorf("decode nodes: %w", err)
	}
	for _, n := range nodeList.Items {
		ready := false
		for _, c := range n.Status.Conditions {
			if c.Type == "Ready" && c.Status == "True" {
				ready = true
			}
		}
		snap.Nodes = append(snap.Nodes, NodeInfo{
			Name:           n.Metadata.Name,
			KubeletVersion: n.Status.NodeInfo.KubeletVersion,
			Ready:          ready,
			Unschedulable:  n.Spec.Unschedulable,
		})
	}

	if pdbOut, err := kubectlRunner(runCtx, kubectlPath, buildArgs("get", "pdb", "-A", "-o", "json")); err == nil {
		var pdbList struct {
			Items []struct {
				Metadata struct {
					Name        string            `json:"name"`
					Namespace   string            `json:"namespace"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
				Spec struct {
					MinAvailable               any    `json:"minAvailable"`
					MaxUnavailable             any    `json:"maxUnavailable"`
					UnhealthyPodEvictionPolicy string `json:"unhealthyPodEvictionPolicy"`
				} `json:"spec"`
				Status struct {
					ExpectedPods       int `json:"expectedPods"`
					CurrentHealthy     int `json:"currentHealthy"`
					DisruptionsAllowed int `json:"disruptionsAllowed"`
				} `json:"status"`
			} `json:"items"`
		}
		if json.Unmarshal(pdbOut, &pdbList) == nil {
			for _, p := range pdbList.Items {
				minStr, maxStr := "", ""
				if p.Spec.MinAvailable != nil {
					minStr = fmt.Sprint(p.Spec.MinAvailable)
				}
				if p.Spec.MaxUnavailable != nil {
					maxStr = fmt.Sprint(p.Spec.MaxUnavailable)
				}
				snap.PDBs = append(snap.PDBs, PDBStatus{
					Namespace:                  p.Metadata.Namespace,
					Name:                       p.Metadata.Name,
					ExpectedPods:               p.Status.ExpectedPods,
					CurrentHealthy:             p.Status.CurrentHealthy,
					DisruptionsAllowed:         p.Status.DisruptionsAllowed,
					MinAvailable:               minStr,
					MaxUnavailable:             maxStr,
					UnhealthyPodEvictionPolicy: p.Spec.UnhealthyPodEvictionPolicy,
				})
				if ref, ok := extractLastAppliedRef(p.Metadata.Annotations, p.Metadata.Namespace, p.Metadata.Name); ok {
					snap.Resources = append(snap.Resources, ref)
				}
			}
		}
	} else {
		snap.CollectionWarnings = append(snap.CollectionWarnings,
			fmt.Sprintf("Failed to collect PodDisruptionBudgets (`kubectl get pdb -A`): %v", err))
	}

	addonSeen := map[string]bool{}
	for _, kindRes := range []string{"deployments", "statefulsets", "daemonsets"} {
		out, getErr := kubectlRunner(runCtx, kubectlPath, buildArgs("get", kindRes, "-A", "-o", "json"))
		if getErr != nil {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Failed to collect %s (`kubectl get %s -A`): %v", kindRes, kindRes, getErr))
			continue
		}
		var objList struct {
			Items []struct {
				APIVersion string `json:"apiVersion"`
				Kind       string `json:"kind"`
				Metadata   struct {
					Name        string            `json:"name"`
					Namespace   string            `json:"namespace"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
				Spec struct {
					Replicas *int32 `json:"replicas"`
					Template struct {
						Spec struct {
							Containers []struct {
								Image string `json:"image"`
							} `json:"containers"`
						} `json:"spec"`
					} `json:"template"`
				} `json:"spec"`
				Status struct {
					Replicas int32 `json:"replicas"`
				} `json:"status"`
			} `json:"items"`
		}
		if json.Unmarshal(out, &objList) != nil {
			continue
		}
		for _, item := range objList.Items {
			apiVer := item.APIVersion
			if ref, ok := extractLastAppliedRef(item.Metadata.Annotations, item.Metadata.Namespace, item.Metadata.Name); ok {
				apiVer = ref.APIVersion
			}
			snap.Resources = append(snap.Resources, ResourceRef{
				APIVersion: apiVer,
				Kind:       item.Kind,
				Namespace:  item.Metadata.Namespace,
				Name:       item.Metadata.Name,
			})

			if (item.Kind == "Deployment" || item.Kind == "StatefulSet") && !isSystemOrNonProd(item.Metadata.Namespace) {
				replicas := int32(1)
				if item.Spec.Replicas != nil {
					replicas = *item.Spec.Replicas
				}
				effective := replicas
				if item.Status.Replicas > effective {
					effective = item.Status.Replicas
				}
				if effective == 1 {
					label := item.Metadata.Namespace + "/" + item.Metadata.Name
					if item.Kind == "StatefulSet" {
						label = "sts/" + label
					}
					snap.SingleReplicaProds = append(snap.SingleReplicaProds, label)
				}
			}

			for _, c := range item.Spec.Template.Spec.Containers {
				if addon, ok := detectAddon(item.Metadata.Namespace, c.Image); ok {
					key := addon.Namespace + "/" + addon.Name + ":" + addon.Version
					if !addonSeen[key] {
						addonSeen[key] = true
						snap.Addons = append(snap.Addons, addon)
					}
				}
			}
		}
	}

	for _, resType := range []string{"ingresses", "hpa", "cronjobs", "flowschemas", "prioritylevelconfigurations"} {
		out, getErr := kubectlRunner(runCtx, kubectlPath, buildArgs("get", resType, "-A", "-o", "json"))
		if getErr != nil {
			snap.CollectionWarnings = append(snap.CollectionWarnings,
				fmt.Sprintf("Skipped %s API check (`kubectl get %s`): %v", resType, resType, getErr))
			continue
		}
		var genericList struct {
			Items []struct {
				APIVersion string `json:"apiVersion"`
				Kind       string `json:"kind"`
				Metadata   struct {
					Name        string            `json:"name"`
					Namespace   string            `json:"namespace"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
			} `json:"items"`
		}
		if json.Unmarshal(out, &genericList) != nil {
			continue
		}
		for _, item := range genericList.Items {
			apiVer := item.APIVersion
			if ref, ok := extractLastAppliedRef(item.Metadata.Annotations, item.Metadata.Namespace, item.Metadata.Name); ok {
				apiVer = ref.APIVersion
			}
			snap.Resources = append(snap.Resources, ResourceRef{
				APIVersion: apiVer,
				Kind:       item.Kind,
				Namespace:  item.Metadata.Namespace,
				Name:       item.Metadata.Name,
			})
		}
	}

	return snap, nil
}

func extractLastAppliedRef(annotations map[string]string, ns, name string) (ResourceRef, bool) {
	if len(annotations) == 0 {
		return ResourceRef{}, false
	}
	raw := annotations["kubectl.kubernetes.io/last-applied-configuration"]
	if raw == "" {
		return ResourceRef{}, false
	}
	var applied struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
	}
	if err := json.Unmarshal([]byte(raw), &applied); err != nil || applied.APIVersion == "" || applied.Kind == "" {
		return ResourceRef{}, false
	}
	return ResourceRef{
		APIVersion: applied.APIVersion,
		Kind:       applied.Kind,
		Namespace:  ns,
		Name:       name,
	}, true
}

var nonProdOrSystemTokens = map[string]bool{
	"kube":    true,
	"dev":     true,
	"develop": true,
	"staging": true,
	"stage":   true,
	"qa":      true,
	"test":    true,
	"testing": true,
	"sandbox": true,
	"preview": true,
	"uat":     true,
}

func isSystemOrNonProd(ns string) bool {
	l := strings.ToLower(ns)
	if strings.HasPrefix(l, "kube-") || l == "argocd" || l == "cert-manager" || l == "karpenter" || l == "cilium-system" || l == "monitoring" {
		return true
	}
	parts := strings.FieldsFunc(l, func(r rune) bool {
		return r == '-' || r == '_' || r == '.'
	})
	for _, p := range parts {
		if nonProdOrSystemTokens[p] {
			return true
		}
	}
	return false
}

func detectAddon(ns, image string) (AddonController, bool) {
	lower := strings.ToLower(image)
	repoPath := lower
	if idx := strings.Index(repoPath, "@"); idx != -1 {
		repoPath = repoPath[:idx]
	}
	if colon := strings.LastIndex(repoPath, ":"); colon > strings.LastIndex(repoPath, "/") {
		repoPath = repoPath[:colon]
	}
	baseName := repoPath
	if slash := strings.LastIndex(repoPath, "/"); slash != -1 {
		baseName = repoPath[slash+1:]
	}

	known := []struct {
		key       string
		pathMatch string
		exactBase string
	}{
		{"cilium", "cilium/cilium", ""},
		{"karpenter", "karpenter/controller", ""},
		{"argocd", "argoproj/argocd", ""},
		{"cert-manager", "cert-manager-controller", ""},
		{"ingress-nginx", "ingress-nginx/controller", ""},
		{"ingress-nginx", "nginx-ingress-controller", ""},
		{"aws-vpc-cni", "amazon-k8s-cni", ""},
		{"aws-ebs-csi-driver", "aws-ebs-csi-driver", ""},
		{"aws-load-balancer-controller", "aws-load-balancer-controller", ""},
		{"coredns", "", "coredns"},
	}
	for _, k := range known {
		matched := false
		if k.exactBase != "" && baseName == k.exactBase {
			matched = true
		} else if k.pathMatch != "" && strings.Contains(repoPath, k.pathMatch) {
			matched = true
		}
		if matched {
			ver := extractImageTag(image)
			return AddonController{Name: k.key, Namespace: ns, Image: image, Version: ver}, true
		}
	}
	return AddonController{}, false
}

func extractImageTag(image string) string {
	clean := image
	if idx := strings.Index(clean, "@"); idx != -1 {
		clean = clean[:idx]
	}
	lastColon := strings.LastIndex(clean, ":")
	lastSlash := strings.LastIndex(clean, "/")
	if lastColon > lastSlash {
		return clean[lastColon+1:]
	}
	return ""
}

func isDefaultRunner() bool {
	return fmt.Sprintf("%p", kubectlRunner) == fmt.Sprintf("%p", runKubectlExec)
}

func runKubectlExec(ctx context.Context, binary string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	out, readErr := io.ReadAll(io.LimitReader(stdoutPipe, MaxSnapshotBytes+1))
	waitErr := cmd.Wait()
	if int64(len(out)) > MaxSnapshotBytes {
		return nil, fmt.Errorf("kubectl output exceeded maximum size (%d MiB)", MaxSnapshotBytes/(1<<20))
	}
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%w: %s", waitErr, msg)
		}
		return nil, waitErr
	}
	return out, nil
}
