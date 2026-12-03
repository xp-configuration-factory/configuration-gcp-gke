package main

import (
	"strings"

	"github.com/crossplane/function-sdk-go/resource"
)

// observedState is what the function derives from the XR and from the
// composed resources Crossplane observed in earlier reconciles.
type observedState struct {
	name      string // the XR's name
	namespace string // the XR's namespace

	serviceAccountEmail string
	// serviceAccountReady is true once the ServiceAccount reports Ready=True.
	serviceAccountReady bool
	// projectID is spec.parameters.project, or the project the observed
	// ServiceAccount or Cluster reports when that is unset.
	projectID string

	clusterObserved bool
	clusterName     string
	kubeconfig      []byte

	nodePoolMachineType string
}

func (s *observedState) workloadPool() string { return s.projectID + ".svc.id.goog" }

func (s *observedState) connectionSecretName() string { return s.name + "-connection" }

// composeCluster reports whether the resources that need the ServiceAccount's
// email are composed yet.
func (s *observedState) composeCluster() bool {
	return s.serviceAccountEmail != "" && s.serviceAccountReady
}

func getString(r resource.ObservedComposed, path string) string {
	if r.Resource == nil {
		return ""
	}
	s, _ := r.Resource.GetString(path)
	return s
}

// observe reads the observed XR and composed resources.
func observe(p *parameters, name, namespace string, observed map[resource.Name]resource.ObservedComposed) *observedState {
	st := &observedState{name: name, namespace: namespace}

	sa, hasSA := observed[keyServiceAccount]
	if hasSA {
		st.serviceAccountEmail = getString(sa, "status.atProvider.email")
		st.serviceAccountReady = isReady(sa)
	}

	// The project: explicit parameter, else the one in the ServiceAccount's
	// id ("projects/<project>/serviceAccounts/<email>"), else the Cluster's.
	derived := ""
	if hasSA {
		if parts := strings.Split(getString(sa, "status.atProvider.id"), "/"); len(parts) >= 2 && parts[0] == "projects" {
			derived = parts[1]
		}
	}
	cl, hasCluster := observed[keyCluster]
	if derived == "" && hasCluster {
		derived = getString(cl, "status.atProvider.project")
	}
	st.projectID = p.project
	if st.projectID == "" {
		st.projectID = derived
	}

	st.clusterName = p.id
	if hasCluster {
		st.clusterObserved = true
		st.kubeconfig = cl.ConnectionDetails["kubeconfig"]
		if n := getString(cl, "metadata.name"); n != "" {
			st.clusterName = n
		}
	}

	st.nodePoolMachineType = p.instanceType
	if np, ok := observed[keyNodePool]; ok && np.Resource != nil {
		if mt := machineType(np); mt != "" {
			st.nodePoolMachineType = mt
		}
	}
	return st
}

// isReady reports whether the resource has a Ready condition that is True.
func isReady(r resource.ObservedComposed) bool {
	if r.Resource == nil {
		return false
	}
	v, err := r.Resource.GetValue("status.conditions")
	if err != nil {
		return false
	}
	conds, _ := v.([]any)
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if m["type"] == "Ready" && m["status"] == "True" {
			return true
		}
	}
	return false
}

// machineType reads the machine type of the observed NodePool. upjet
// serializes nodeConfig as either a single object or a single-element list,
// depending on the provider version, so both shapes are handled.
func machineType(np resource.ObservedComposed) string {
	v, err := np.Resource.GetValue("status.atProvider.nodeConfig")
	if err != nil {
		return ""
	}
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return ""
		}
		v = list[0]
	}
	m, _ := v.(map[string]any)
	s, _ := m["machineType"].(string)
	return s
}
