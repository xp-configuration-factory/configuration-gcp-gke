// Package main generates the E2ETest for the GKE composite: a Network XR and a GKE XR on one control plane, waited
// for until both are Ready and Synced, then deleted. The test carries no credential value: the ProviderConfig
// authenticates through workload identity federation.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	gcpv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/v1beta1"
	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

const (
	namespace  = "default"
	gcpRegion  = "us-west2"
	gcpProject = "crossplane-playground"
)

func main() {
	// KCL models fill in schema defaults when an object is built, so each default the previous KCL test sent is
	// set here explicitly: managementPolicies ["*"], nodes.diskSizeGb 20, crossplane.state Running,
	// setupTimeoutSeconds 600 and cleanupTimeoutSeconds 600.
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](networkXR(), gkeXR())
	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](providerConfig())
	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2etest-gke-cluster")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version: ptr.To("2.0.2-up.5"),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelRapid),
				},
				State: ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
			},
			DefaultConditions:     &[]string{"Ready", "Synced"},
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SkipDelete:            ptr.To(false),
			TimeoutSeconds:        ptr.To(4500),
			SetupTimeoutSeconds:   ptr.To(600),
			CleanupTimeoutSeconds: ptr.To(600),
		},
	}
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// networkXR is the network the GKE cluster is created in.
func networkXR() platformgcpv1alpha1.Network {
	return platformgcpv1alpha1.Network{
		APIVersion: ptr.To(platformgcpv1alpha1.NetworkAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2e-gke-cluster-network"), Namespace: ptr.To(namespace)},
		Spec: &platformgcpv1alpha1.NetworkSpec{
			Parameters: &platformgcpv1alpha1.NetworkSpecParameters{
				ID:     ptr.To("e2e-gke-cluster"),
				Region: ptr.To(gcpRegion),
				ManagementPolicies: &[]platformgcpv1alpha1.NetworkSpecParametersManagementPoliciesItem{
					platformgcpv1alpha1.NetworkSpecParametersManagementPoliciesItemNetworkSpecParametersManagementPoliciesItem,
				},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}
}

// gkeXR is the GKE cluster that selects the network by its id.
func gkeXR() platformgcpv1alpha1.GKE {
	return platformgcpv1alpha1.GKE{
		APIVersion: ptr.To(platformgcpv1alpha1.GKEApiVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.GKEKindGKE),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2e-gke-cluster"), Namespace: ptr.To(namespace)},
		Spec: &platformgcpv1alpha1.GKESpec{
			Parameters: &platformgcpv1alpha1.GKESpecParameters{
				ID:      ptr.To("e2e-gke-cluster"),
				Project: ptr.To(gcpProject),
				Region:  ptr.To(gcpRegion),
				Version: ptr.To(platformgcpv1alpha1.GKESpecParametersVersion134),
				Nodes: &platformgcpv1alpha1.GKESpecParametersNodes{
					Count:        ptr.To(1),
					InstanceType: ptr.To("e2-medium"),
					DiskSizeGb:   ptr.To(20),
				},
				ManagementPolicies: &[]platformgcpv1alpha1.GKESpecParametersManagementPoliciesItem{
					platformgcpv1alpha1.GKESpecParametersManagementPoliciesItemGKESpecParametersManagementPoliciesItem,
				},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}
}

// providerConfig authenticates the GCP provider through workload identity federation (no credential value).
func providerConfig() gcpv1beta1.ProviderConfig {
	return gcpv1beta1.ProviderConfig{
		APIVersion: ptr.To(gcpv1beta1.ProviderConfigAPIVersiongcpMUpboundIoV1Beta1),
		Kind:       ptr.To(gcpv1beta1.ProviderConfigKindProviderConfig),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("default"), Namespace: ptr.To(namespace)},
		Spec: &gcpv1beta1.ProviderConfigSpec{
			ProjectID: ptr.To(gcpProject),
			Credentials: &gcpv1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(gcpv1beta1.ProviderConfigSpecCredentialsSourceUpbound),
				Upbound: &gcpv1beta1.ProviderConfigSpecCredentialsUpbound{
					Federation: &gcpv1beta1.ProviderConfigSpecCredentialsUpboundFederation{
						ProviderID:     ptr.To("projects/283222062215/locations/global/workloadIdentityPools/solutions-upbound-oidc-pool/providers/solutions-u5d-oidc-pool"),
						ServiceAccount: ptr.To("solutions-u5d-service-account@crossplane-playground.iam.gserviceaccount.com"),
					},
				},
			},
		},
	}
}

// resourcesToItems converts typed resources and plain maps into the item type of a test field.
func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
