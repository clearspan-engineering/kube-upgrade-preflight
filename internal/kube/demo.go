package kube

// DemoSnapshot returns a realistic EKS 1.30 cluster preparing to upgrade toward 1.32,
// illustrating real upgrade blockers (multi-minor jump, removed FlowSchema v1beta3 API,
// drain-deadlocking PDB, outdated Cilium & Karpenter controllers, and a NotReady node).
func DemoSnapshot() *Snapshot {
	return &Snapshot{
		ClusterName:         "eks-prod-us-east-1 (demo)",
		Source:              "demo",
		ControlPlaneVersion: "v1.30.8-eks-2d5f260",
		Nodes: []NodeInfo{
			{Name: "ip-10-0-1-11.ec2.internal", KubeletVersion: "v1.30.8-eks-2d5f260", Ready: true},
			{Name: "ip-10-0-1-12.ec2.internal", KubeletVersion: "v1.30.8-eks-2d5f260", Ready: true},
			{Name: "ip-10-0-1-13.ec2.internal", KubeletVersion: "v1.29.6-eks-1552ad0", Ready: true},
			{Name: "ip-10-0-1-14.ec2.internal", KubeletVersion: "v1.28.11-eks-036c24b", Ready: true},
			{Name: "ip-10-0-1-15.ec2.internal", KubeletVersion: "v1.30.8-eks-2d5f260", Ready: false, Unschedulable: true},
		},
		Resources: []ResourceRef{
			{APIVersion: "flowcontrol.apiserver.k8s.io/v1beta3", Kind: "FlowSchema", Name: "custom-priority-api"},
			{APIVersion: "policy/v1beta1", Kind: "PodDisruptionBudget", Namespace: "legacy-billing", Name: "billing-pdb"},
			{APIVersion: "networking.k8s.io/v1", Kind: "Ingress", Namespace: "prod-payments", Name: "payments-ingress"},
			{APIVersion: "admissionregistration.k8s.io/v1beta1", Kind: "ValidatingAdmissionPolicy", Name: "require-signed-images"},
			{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "prod-payments", Name: "payments-api"},
		},
		PDBs: []PDBStatus{
			{Namespace: "prod-payments", Name: "payments-api-pdb", ExpectedPods: 6, CurrentHealthy: 6, DisruptionsAllowed: 2, MinAvailable: "4"},
			{Namespace: "prod-ledger", Name: "ledger-singleton-pdb", ExpectedPods: 1, CurrentHealthy: 1, DisruptionsAllowed: 0, MinAvailable: "100%"},
			{Namespace: "prod-cache", Name: "redis-strict-pdb", ExpectedPods: 3, CurrentHealthy: 3, DisruptionsAllowed: 0, MaxUnavailable: "0"},
		},
		Addons: []AddonController{
			{Name: "cilium", Namespace: "kube-system", Image: "quay.io/cilium/cilium:v1.15.6", Version: "v1.15.6"},
			{Name: "karpenter", Namespace: "karpenter", Image: "public.ecr.aws/karpenter/controller:v0.37.0", Version: "v0.37.0"},
			{Name: "argocd", Namespace: "argocd", Image: "quay.io/argoproj/argocd:v2.13.2", Version: "v2.13.2"},
			{Name: "cert-manager", Namespace: "cert-manager", Image: "quay.io/jetstack/cert-manager-controller:v1.14.4", Version: "v1.14.4"},
		},
		SingleReplicaProds: []string{
			"prod-ledger/ledger-coordinator",
			"prod-ai/mcp-gateway",
		},
	}
}
