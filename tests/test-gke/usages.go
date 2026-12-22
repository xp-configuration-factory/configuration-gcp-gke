package main

import (
	"fmt"
	"strings"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	cloudplatformv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/cloudplatform/v1beta1"
)

// Deletion ordering: once the ProviderConfigs and the resources they depend on exist, the cluster, the node pool
// and the ProviderConfigs' credentials (service account, key, IAM binding) are each guarded by both ProviderConfigs,
// so in-cluster Releases and Objects are deleted first. Every observed resource gets its own name, so each
// reference is shown to point at the right resource.

type usageRef struct {
	resName    string
	apiVersion string
	kind       string
}

var (
	usedResources = []usageRef{
		{"gkecluster", "container.gcp.m.upbound.io/v1beta1", "Cluster"},
		{"node-pool", "container.gcp.m.upbound.io/v1beta1", "NodePool"},
		{"serviceaccount", "cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccount"},
		{"serviceaccountkey", "cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccountKey"},
		{"projectiammember", "cloudplatform.gcp.m.upbound.io/v1beta1", "ProjectIAMMember"},
	}
	usingProviderConfigs = []usageRef{
		{"providerConfigHelm", "helm.m.crossplane.io/v1beta1", "ProviderConfig"},
		{"providerConfigKubernetes", "kubernetes.m.crossplane.io/v1alpha1", "ProviderConfig"},
	}
)

func observedName(resName string) string { return xrName + "-" + strings.ToLower(resName) }

func compositionName(resName string) map[string]string {
	return map[string]string{"crossplane.io/composition-resource-name": resName}
}

// usageObservedResources are the resources the Usages refer to, each under a name of its own.
func usageObservedResources() []any {
	sa := observedServiceAccount()
	sa.Metadata = metadata(observedName("serviceaccount"), namespace, nil, compositionName("serviceaccount"))
	cluster := observedCluster()
	cluster.Metadata = metadata(observedName("gkecluster"), namespace, nil, compositionName("gkecluster"))
	pool := observedNodePool()
	pool.Metadata = metadata(observedName("node-pool"), namespace, nil, compositionName("node-pool"))
	return []any{
		sa,
		cluster,
		pool,
		cloudplatformv1beta1.ServiceAccountKey{
			APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountKeyAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
			Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKeyKindServiceAccountKey),
			Metadata:   metadata(observedName("serviceaccountkey"), namespace, nil, compositionName("serviceaccountkey")),
			Spec: &cloudplatformv1beta1.ServiceAccountKeySpec{
				ForProvider: &cloudplatformv1beta1.ServiceAccountKeySpecForProvider{
					ServiceAccountIDSelector: &cloudplatformv1beta1.ServiceAccountKeySpecForProviderServiceAccountIDSelector{
						MatchControllerRef: ptr.To(true),
					},
				},
			},
		},
		cloudplatformv1beta1.ProjectIAMMember{
			APIVersion: ptr.To(cloudplatformv1beta1.ProjectIAMMemberAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
			Kind:       ptr.To(cloudplatformv1beta1.ProjectIAMMemberKindProjectIAMMember),
			Metadata:   metadata(observedName("projectiammember"), namespace, nil, compositionName("projectiammember")),
			Spec: &cloudplatformv1beta1.ProjectIAMMemberSpec{
				ForProvider: &cloudplatformv1beta1.ProjectIAMMemberSpecForProvider{
					Role:    ptr.To("roles/container.admin"),
					Member:  ptr.To("serviceAccount:" + saEmail),
					Project: ptr.To(project),
				},
			},
		},
		helmv1beta1.ProviderConfig{
			APIVersion: ptr.To(helmv1beta1.ProviderConfigAPIVersionhelmMCrossplaneIoV1Beta1),
			Kind:       ptr.To(helmv1beta1.ProviderConfigKindProviderConfig),
			Metadata:   metadata(observedName("providerConfigHelm"), namespace, nil, compositionName("providerConfigHelm")),
			Spec: &helmv1beta1.ProviderConfigSpec{
				Credentials: &helmv1beta1.ProviderConfigSpecCredentials{
					Source: ptr.To(helmv1beta1.ProviderConfigSpecCredentialsSourceSecret),
				},
			},
		},
		kubernetesv1alpha1.ProviderConfig{
			APIVersion: ptr.To(kubernetesv1alpha1.ProviderConfigAPIVersionkubernetesMCrossplaneIoV1Alpha1),
			Kind:       ptr.To(kubernetesv1alpha1.ProviderConfigKindProviderConfig),
			Metadata:   metadata(observedName("providerConfigKubernetes"), namespace, nil, compositionName("providerConfigKubernetes")),
			Spec: &kubernetesv1alpha1.ProviderConfigSpec{
				Credentials: &kubernetesv1alpha1.ProviderConfigSpecCredentials{
					Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecCredentialsSourceSecret),
				},
			},
		},
	}
}

// usageResources asserts one Usage for every pair of a guarded resource and a ProviderConfig. The whole spec is
// asserted, so no field can go missing unnoticed.
func usageResources() []any {
	var out []any
	for _, used := range usedResources {
		for _, user := range usingProviderConfigs {
			out = append(out, map[string]any{
				"apiVersion": "protection.crossplane.io/v1beta1",
				"kind":       "Usage",
				"metadata": map[string]any{
					"annotations": compositionName(fmt.Sprintf("usage-%s-by-%s", used.resName, user.resName)),
				},
				"spec": map[string]any{
					"replayDeletion": true,
					"reason":         fmt.Sprintf("%s must stay until every in-cluster resource using %s is deleted", used.resName, user.resName),
					"of": map[string]any{
						"apiVersion":  used.apiVersion,
						"kind":        used.kind,
						"resourceRef": map[string]any{"name": observedName(used.resName)},
					},
					"by": map[string]any{
						"apiVersion":  user.apiVersion,
						"kind":        user.kind,
						"resourceRef": map[string]any{"name": observedName(user.resName)},
					},
				},
			})
		}
	}
	return out
}
