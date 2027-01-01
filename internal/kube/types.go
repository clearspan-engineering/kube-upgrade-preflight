package kube

import (
	"fmt"
	"strconv"
	"strings"
)

type SemVer struct {
	Major      int
	Minor      int
	Patch      int
	PreRelease string
}

func (v SemVer) IsZero() bool {
	return v.Major == 0 && v.Minor == 0 && v.Patch == 0
}

func (v SemVer) String() string {
	base := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.PreRelease != "" {
		return base + "-" + v.PreRelease
	}
	return base
}

func (v SemVer) MinorString() string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

func (v SemVer) Compare(o SemVer) int {
	if v.Major != o.Major {
		if v.Major < o.Major {
			return -1
		}
		return 1
	}
	if v.Minor != o.Minor {
		if v.Minor < o.Minor {
			return -1
		}
		return 1
	}
	if v.Patch != o.Patch {
		if v.Patch < o.Patch {
			return -1
		}
		return 1
	}
	if v.PreRelease == o.PreRelease {
		return 0
	}
	if v.PreRelease == "" {
		return 1
	}
	if o.PreRelease == "" {
		return -1
	}
	if v.PreRelease < o.PreRelease {
		return -1
	}
	return 1
}

func ParseVersion(raw string) (SemVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return SemVer{}, fmt.Errorf("empty version string")
	}

	if idx := strings.Index(s, "+"); idx != -1 {
		s = s[:idx]
	}

	pre := ""
	if idx := strings.Index(s, "-"); idx != -1 {
		suffix := s[idx+1:]
		s = s[:idx]
		lower := strings.ToLower(suffix)
		if strings.HasPrefix(lower, "alpha") || strings.HasPrefix(lower, "beta") || strings.HasPrefix(lower, "rc") {
			pre = lower
		}
	}

	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return SemVer{}, fmt.Errorf("invalid version %q", raw)
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil || maj < 0 {
		return SemVer{}, fmt.Errorf("invalid major version in %q", raw)
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil || min < 0 {
		return SemVer{}, fmt.Errorf("invalid minor version in %q", raw)
	}
	patch := 0
	if len(parts) == 3 {
		if parts[2] == "" {
			return SemVer{}, fmt.Errorf("empty patch version in %q", raw)
		}
		patch, err = strconv.Atoi(parts[2])
		if err != nil || patch < 0 {
			return SemVer{}, fmt.Errorf("invalid patch version in %q", raw)
		}
	}
	return SemVer{Major: maj, Minor: min, Patch: patch, PreRelease: pre}, nil
}

type Snapshot struct {
	ClusterName         string            `json:"clusterName"`
	Source              string            `json:"source"`
	ControlPlaneVersion string            `json:"controlPlaneVersion,omitempty"`
	CollectionWarnings  []string          `json:"collectionWarnings,omitempty"`
	Nodes               []NodeInfo        `json:"nodes"`
	Resources           []ResourceRef     `json:"resources"`
	PDBs                []PDBStatus       `json:"pdbs"`
	Addons              []AddonController `json:"addons"`
	SingleReplicaProds  []string          `json:"singleReplicaProds"`
}

type NodeInfo struct {
	Name           string `json:"name"`
	KubeletVersion string `json:"kubeletVersion"`
	Ready          bool   `json:"ready"`
	Unschedulable  bool   `json:"unschedulable"`
}

type ResourceRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
	SourceFile string `json:"sourceFile,omitempty"`
}

type PDBStatus struct {
	Namespace                  string `json:"namespace"`
	Name                       string `json:"name"`
	ExpectedPods               int    `json:"expectedPods"`
	CurrentHealthy             int    `json:"currentHealthy"`
	DisruptionsAllowed         int    `json:"disruptionsAllowed"`
	MinAvailable               string `json:"minAvailable,omitempty"`
	MaxUnavailable             string `json:"maxUnavailable,omitempty"`
	UnhealthyPodEvictionPolicy string `json:"unhealthyPodEvictionPolicy,omitempty"`
}

type AddonController struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Image     string `json:"image"`
	Version   string `json:"version"`
}
