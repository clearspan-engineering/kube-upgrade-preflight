package checker

import "github.com/clearspan-engineering/kube-upgrade-preflight/internal/kube"

// APIRule documents a removed or deprecated Kubernetes API group/version/kind.
// A zero RemovedIn indicates the API is deprecated with no scheduled removal version.
type APIRule struct {
	APIVersion   string
	Kind         string // empty means match any kind in this apiVersion
	RemovedIn    kube.SemVer
	DeprecatedIn kube.SemVer
	Replacement  string
	Notes        string
}

// KnownAPIRules captures real Kubernetes 1.22–1.34 API removals and deprecations.
var KnownAPIRules = []APIRule{
	{
		APIVersion:   "apiextensions.k8s.io/v1beta1",
		Kind:         "CustomResourceDefinition",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 22},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 16},
		Replacement:  "apiextensions.k8s.io/v1 CustomResourceDefinition",
		Notes:        "Removed in Kubernetes 1.22; requires structural OpenAPI v3 schema.",
	},
	{
		APIVersion:   "admissionregistration.k8s.io/v1beta1",
		Kind:         "MutatingWebhookConfiguration",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 22},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 16},
		Replacement:  "admissionregistration.k8s.io/v1 MutatingWebhookConfiguration",
		Notes:        "Removed in Kubernetes 1.22.",
	},
	{
		APIVersion:   "admissionregistration.k8s.io/v1beta1",
		Kind:         "ValidatingWebhookConfiguration",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 22},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 16},
		Replacement:  "admissionregistration.k8s.io/v1 ValidatingWebhookConfiguration",
		Notes:        "Removed in Kubernetes 1.22.",
	},
	{
		APIVersion:   "networking.k8s.io/v1beta1",
		Kind:         "Ingress",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 22},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 19},
		Replacement:  "networking.k8s.io/v1 Ingress (or gateway.networking.k8s.io/v1 HTTPRoute)",
		Notes:        "Removed in Kubernetes 1.22; manifests will fail server-side apply.",
	},
	{
		APIVersion:   "policy/v1beta1",
		Kind:         "PodSecurityPolicy",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 25},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 21},
		Replacement:  "Pod Security Admission (PSA) or Kyverno / OPA Gatekeeper",
		Notes:        "Removed in Kubernetes 1.25.",
	},
	{
		APIVersion:   "policy/v1beta1",
		Kind:         "PodDisruptionBudget",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 25},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 21},
		Replacement:  "policy/v1 PodDisruptionBudget",
		Notes:        "Removed in Kubernetes 1.25; stale GitOps/Helm charts still ship v1beta1.",
	},
	{
		APIVersion:   "batch/v1beta1",
		Kind:         "CronJob",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 25},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 21},
		Replacement:  "batch/v1 CronJob",
		Notes:        "Removed in Kubernetes 1.25.",
	},
	{
		APIVersion:   "discovery.k8s.io/v1beta1",
		Kind:         "EndpointSlice",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 25},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 21},
		Replacement:  "discovery.k8s.io/v1 EndpointSlice",
		Notes:        "Removed in Kubernetes 1.25.",
	},
	{
		APIVersion:   "autoscaling/v2beta2",
		Kind:         "HorizontalPodAutoscaler",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 26},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 23},
		Replacement:  "autoscaling/v2 HorizontalPodAutoscaler",
		Notes:        "Removed in Kubernetes 1.26.",
	},
	{
		APIVersion:   "storage.k8s.io/v1beta1",
		Kind:         "CSIStorageCapacity",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 27},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 24},
		Replacement:  "storage.k8s.io/v1 CSIStorageCapacity",
		Notes:        "Removed in Kubernetes 1.27.",
	},
	{
		APIVersion:   "flowcontrol.apiserver.k8s.io/v1beta2",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 29},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 26},
		Replacement:  "flowcontrol.apiserver.k8s.io/v1",
		Notes:        "FlowSchema and PriorityLevelConfiguration v1beta2 removed in 1.29.",
	},
	{
		APIVersion:   "flowcontrol.apiserver.k8s.io/v1beta3",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 32},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 29},
		Replacement:  "flowcontrol.apiserver.k8s.io/v1",
		Notes:        "FlowSchema and PriorityLevelConfiguration v1beta3 removed in Kubernetes 1.32.",
	},
	{
		APIVersion:   "resource.k8s.io/v1alpha2",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 32},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 31},
		Replacement:  "resource.k8s.io/v1beta1 (Dynamic Resource Allocation)",
		Notes:        "DRA v1alpha2 APIs removed in Kubernetes 1.32.",
	},
	{
		APIVersion:   "admissionregistration.k8s.io/v1beta1",
		Kind:         "ValidatingAdmissionPolicy",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 34},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 30},
		Replacement:  "admissionregistration.k8s.io/v1 ValidatingAdmissionPolicy",
		Notes:        "Graduated to GA in 1.30; migrate away from v1beta1 ahead of removal.",
	},
	{
		APIVersion:   "admissionregistration.k8s.io/v1beta1",
		Kind:         "ValidatingAdmissionPolicyBinding",
		RemovedIn:    kube.SemVer{Major: 1, Minor: 34},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 30},
		Replacement:  "admissionregistration.k8s.io/v1 ValidatingAdmissionPolicyBinding",
		Notes:        "Graduated to GA in 1.30; migrate alongside ValidatingAdmissionPolicy.",
	},
	{
		APIVersion:   "v1",
		Kind:         "Endpoints",
		RemovedIn:    kube.SemVer{},
		DeprecatedIn: kube.SemVer{Major: 1, Minor: 33},
		Replacement:  "discovery.k8s.io/v1 EndpointSlice",
		Notes:        "Deprecated in Kubernetes 1.33 in favor of EndpointSlice for large-cluster scalability (no removal date scheduled).",
	},
}

// MinAddonVersion returns the recommended minimum add-on controller version for a target Kubernetes release.
func MinAddonVersion(addonName string, target kube.SemVer) (kube.SemVer, bool) {
	is133Plus := target.Major > 1 || (target.Major == 1 && target.Minor >= 33)
	is132Plus := target.Major > 1 || (target.Major == 1 && target.Minor >= 32)
	switch addonName {
	case "cilium":
		if is133Plus {
			return kube.SemVer{Major: 1, Minor: 17, Patch: 0}, true
		}
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 16, Patch: 5}, true
		}
		return kube.SemVer{Major: 1, Minor: 15, Patch: 6}, true
	case "karpenter":
		if is133Plus {
			return kube.SemVer{Major: 1, Minor: 3, Patch: 0}, true
		}
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 1, Patch: 0}, true
		}
		return kube.SemVer{Major: 1, Minor: 0, Patch: 0}, true
	case "argocd":
		if is133Plus {
			return kube.SemVer{Major: 2, Minor: 14, Patch: 0}, true
		}
		if is132Plus {
			return kube.SemVer{Major: 2, Minor: 13, Patch: 0}, true
		}
		return kube.SemVer{Major: 2, Minor: 12, Patch: 0}, true
	case "cert-manager":
		if is133Plus {
			return kube.SemVer{Major: 1, Minor: 17, Patch: 0}, true
		}
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 16, Patch: 0}, true
		}
		return kube.SemVer{Major: 1, Minor: 15, Patch: 0}, true
	case "ingress-nginx":
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 12, Patch: 0}, true
		}
		return kube.SemVer{Major: 1, Minor: 11, Patch: 0}, true
	case "coredns":
		return kube.SemVer{Major: 1, Minor: 11, Patch: 3}, true
	case "aws-vpc-cni":
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 19, Patch: 0}, true
		}
		return kube.SemVer{Major: 1, Minor: 18, Patch: 0}, true
	case "aws-ebs-csi-driver":
		if is132Plus {
			return kube.SemVer{Major: 1, Minor: 38, Patch: 0}, true
		}
		return kube.SemVer{Major: 1, Minor: 34, Patch: 0}, true
	case "aws-load-balancer-controller":
		if is132Plus {
			return kube.SemVer{Major: 2, Minor: 11, Patch: 0}, true
		}
		return kube.SemVer{Major: 2, Minor: 9, Patch: 0}, true
	default:
		return kube.SemVer{}, false
	}
}
