package main

import (
	"fmt"

	"github.com/crossplane/function-sdk-go/resource"
)

// ref identifies a composed resource a Usage refers to.
type ref struct {
	key        resource.Name
	apiVersion string
	kind       string
}

// Every Release and Object that runs in the new cluster uses one of the two
// ProviderConfigs, and a ProviderConfig can't be deleted while a managed
// resource still uses it. Keeping the cluster (and with it the kubeconfig in
// its connection secret), the node pool and the credentials the
// ProviderConfigs authenticate with (the service account, its key and its
// container.admin binding) until both ProviderConfigs are gone lets every
// in-cluster resource uninstall first, whoever composed it. Without this the
// cluster goes first, those resources can no longer connect and hang in
// deletion, and the cloud resources their workloads created (load balancers,
// disks) leak.
var (
	usageOf = []ref{
		{keyCluster, "container.gcp.m.upbound.io/v1beta1", "Cluster"},
		{keyNodePool, "container.gcp.m.upbound.io/v1beta1", "NodePool"},
		{keyServiceAccount, "cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccount"},
		{keyServiceAccountKey, "cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccountKey"},
		{keyProjectIAMMember, "cloudplatform.gcp.m.upbound.io/v1beta1", "ProjectIAMMember"},
	}
	usageBy = []ref{
		{keyProviderConfigHelm, "helm.m.crossplane.io/v1beta1", "ProviderConfig"},
		{keyProviderConfigK8s, "kubernetes.m.crossplane.io/v1alpha1", "ProviderConfig"},
	}
)

// usages returns a Usage for every pair of a resource to keep and a
// ProviderConfig that Crossplane has already created. A Usage refers to the
// names Crossplane assigned, so a pair waits until both sides are observed.
// The Usage is a plain map: there is no generated model for its kind.
func usages(observed map[resource.Name]resource.ObservedComposed) map[resource.Name]any {
	out := map[resource.Name]any{}
	for _, of := range usageOf {
		ofName, ok := observedName(observed, of.key)
		if !ok {
			continue
		}
		for _, by := range usageBy {
			byName, ok := observedName(observed, by.key)
			if !ok {
				continue
			}
			out[resource.Name(fmt.Sprintf("usage-%s-by-%s", of.key, by.key))] = map[string]any{
				"apiVersion": "protection.crossplane.io/v1beta1",
				"kind":       "Usage",
				"spec": map[string]any{
					"replayDeletion": true,
					"reason":         fmt.Sprintf("%s must stay until every in-cluster resource using %s is deleted", of.key, by.key),
					"of": map[string]any{
						"apiVersion":  of.apiVersion,
						"kind":        of.kind,
						"resourceRef": map[string]any{"name": ofName},
					},
					"by": map[string]any{
						"apiVersion":  by.apiVersion,
						"kind":        by.kind,
						"resourceRef": map[string]any{"name": byName},
					},
				},
			}
		}
	}
	return out
}

func observedName(observed map[resource.Name]resource.ObservedComposed, key resource.Name) (string, bool) {
	o, ok := observed[key]
	if !ok || o.Resource == nil {
		return "", false
	}
	return o.Resource.GetName(), true
}
