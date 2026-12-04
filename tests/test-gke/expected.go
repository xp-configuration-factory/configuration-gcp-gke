package main

import (
	"time"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	cloudplatformv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/cloudplatform/v1beta1"
	containerv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/container/v1beta1"
	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

// The values of examples/gke-xr.yaml, and what the observed resources report.
const (
	xrName        = "configuration-gcp-gke"
	namespace     = "default"
	project       = "test-project-123"
	region        = "us-west2"
	saEmail       = "test-sa@test-project-123.iam.gserviceaccount.com"
	connSecret    = xrName + "-connection"
	saKeySecret   = xrName + "-sakey"
	clusterSecret = xrName + "-gkecluster" // the cluster's connection secret
	workloadPool  = project + ".svc.id.goog"
)

// expectedResources lists the XR and every resource the composition renders. KCL models fill in schema defaults
// when an object is built, so each default the previous KCL test checked is set here explicitly:
// managementPolicies ["*"] and providerConfigRef (kind ProviderConfig, name default) on the managed resources,
// watch false on the kubernetes Object, nodes.diskSizeGb 20 and the "*" / default parameters on the XR.
func expectedResources() []any {
	return []any{
		compositeXR(),
		serviceAccount(),
		serviceAccountKey(),
		projectIAMMember(),
		gkeCluster(),
		nodePool(),
		helmProviderConfig(),
		kubernetesProviderConfig(),
		workloadIdentityObject(),
		connectionSecret(),
	}
}

func compositeXR() platformgcpv1alpha1.GKE {
	return platformgcpv1alpha1.GKE{
		APIVersion: ptr.To(platformgcpv1alpha1.GKEApiVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.GKEKindGKE),
		Metadata:   metadata(xrName, namespace, nil, nil),
		Spec: &platformgcpv1alpha1.GKESpec{
			Parameters: &platformgcpv1alpha1.GKESpecParameters{
				ID:      ptr.To(xrName),
				Project: ptr.To(project),
				Region:  ptr.To(region),
				Version: ptr.To(platformgcpv1alpha1.GKESpecParametersVersion134),
				Nodes: &platformgcpv1alpha1.GKESpecParametersNodes{
					Count:        ptr.To(1),
					InstanceType: ptr.To("e2-standard-2"),
					DiskSizeGb:   ptr.To(20),
				},
				ManagementPolicies: &[]platformgcpv1alpha1.GKESpecParametersManagementPoliciesItem{
					platformgcpv1alpha1.GKESpecParametersManagementPoliciesItemGKESpecParametersManagementPoliciesItem,
				},
				ProviderConfigName: ptr.To("default"),
			},
		},
		Status: &platformgcpv1alpha1.GKEStatus{
			Gke: &platformgcpv1alpha1.GKEStatusGke{
				"clusterName":  xrName,
				"project":      project,
				"workloadPool": workloadPool,
				"kubeconfigSecretRef": map[string]any{
					"name":      connSecret,
					"namespace": namespace,
					"key":       "kubeconfig",
				},
				"nodePool": map[string]any{
					// reported from the observed node pool, not from the XR's nodes.instanceType
					"instanceType": "n2-standard-4",
				},
			},
		},
	}
}

func serviceAccount() cloudplatformv1beta1.ServiceAccount {
	return cloudplatformv1beta1.ServiceAccount{
		APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKindServiceAccount),
		Metadata: metadata("", "", composedBy(xrName),
			map[string]string{"crossplane.io/external-name": xrName}),
		Spec: &cloudplatformv1beta1.ServiceAccountSpec{
			ManagementPolicies: &[]cloudplatformv1beta1.ServiceAccountSpecManagementPoliciesItem{
				cloudplatformv1beta1.ServiceAccountSpecManagementPoliciesItemServiceAccountSpecManagementPoliciesItem,
			},
			ForProvider: &cloudplatformv1beta1.ServiceAccountSpecForProvider{
				DisplayName: ptr.To(xrName),
			},
			ProviderConfigRef: &cloudplatformv1beta1.ServiceAccountSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
	}
}

func serviceAccountKey() cloudplatformv1beta1.ServiceAccountKey {
	return cloudplatformv1beta1.ServiceAccountKey{
		APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountKeyAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKeyKindServiceAccountKey),
		Metadata:   metadata("", "", composedBy(xrName), nil),
		Spec: &cloudplatformv1beta1.ServiceAccountKeySpec{
			ManagementPolicies: &[]cloudplatformv1beta1.ServiceAccountKeySpecManagementPoliciesItem{
				cloudplatformv1beta1.ServiceAccountKeySpecManagementPoliciesItemServiceAccountKeySpecManagementPoliciesItem,
			},
			ForProvider: &cloudplatformv1beta1.ServiceAccountKeySpecForProvider{
				ServiceAccountIDSelector: &cloudplatformv1beta1.ServiceAccountKeySpecForProviderServiceAccountIDSelector{
					MatchControllerRef: ptr.To(true),
				},
			},
			ProviderConfigRef: &cloudplatformv1beta1.ServiceAccountKeySpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
			WriteConnectionSecretToRef: &cloudplatformv1beta1.ServiceAccountKeySpecWriteConnectionSecretToRef{
				Name: ptr.To(saKeySecret),
			},
		},
	}
}

func projectIAMMember() cloudplatformv1beta1.ProjectIAMMember {
	return cloudplatformv1beta1.ProjectIAMMember{
		APIVersion: ptr.To(cloudplatformv1beta1.ProjectIAMMemberAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ProjectIAMMemberKindProjectIAMMember),
		Metadata: metadata("", "", composedBy(xrName),
			map[string]string{"crossplane.io/external-name": xrName}),
		Spec: &cloudplatformv1beta1.ProjectIAMMemberSpec{
			ManagementPolicies: &[]cloudplatformv1beta1.ProjectIAMMemberSpecManagementPoliciesItem{
				cloudplatformv1beta1.ProjectIAMMemberSpecManagementPoliciesItemProjectIAMMemberSpecManagementPoliciesItem,
			},
			ForProvider: &cloudplatformv1beta1.ProjectIAMMemberSpecForProvider{
				Role:    ptr.To("roles/container.admin"),
				Member:  ptr.To("serviceAccount:" + saEmail),
				Project: ptr.To(project),
			},
			ProviderConfigRef: &cloudplatformv1beta1.ProjectIAMMemberSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
	}
}

func gkeCluster() containerv1beta1.Cluster {
	byNetworkID := &map[string]string{"networks.gcp.platform.upbound.io/network-id": xrName}
	return containerv1beta1.Cluster{
		APIVersion: ptr.To(containerv1beta1.ClusterAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.ClusterKindCluster),
		Metadata:   metadata("", "", composedBy(xrName), nil),
		Spec: &containerv1beta1.ClusterSpec{
			ManagementPolicies: &[]containerv1beta1.ClusterSpecManagementPoliciesItem{
				containerv1beta1.ClusterSpecManagementPoliciesItemClusterSpecManagementPoliciesItem,
			},
			ForProvider: &containerv1beta1.ClusterSpecForProvider{
				Location:                  ptr.To(region),
				DeletionProtection:        ptr.To(false),
				EnableIntranodeVisibility: ptr.To(true),
				InitialNodeCount:          ptr.To[float32](1),
				IPAllocationPolicy: &containerv1beta1.ClusterSpecForProviderIPAllocationPolicy{
					ClusterSecondaryRangeName:  ptr.To("pods"),
					ServicesSecondaryRangeName: ptr.To("services"),
				},
				LoggingService:    ptr.To("logging.googleapis.com/kubernetes"),
				MonitoringService: ptr.To("monitoring.googleapis.com/kubernetes"),
				NetworkSelector: &containerv1beta1.ClusterSpecForProviderNetworkSelector{
					MatchLabels: byNetworkID,
				},
				SubnetworkSelector: &containerv1beta1.ClusterSpecForProviderSubnetworkSelector{
					MatchLabels: byNetworkID,
				},
				NodeVersion:      ptr.To("1.34"),
				MinMasterVersion: ptr.To("1.34"),
				NodeConfig: &containerv1beta1.ClusterSpecForProviderNodeConfig{
					ServiceAccount: ptr.To(saEmail),
				},
				WorkloadIdentityConfig: &containerv1beta1.ClusterSpecForProviderWorkloadIdentityConfig{
					WorkloadPool: ptr.To(workloadPool),
				},
			},
			ProviderConfigRef: &containerv1beta1.ClusterSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
			WriteConnectionSecretToRef: &containerv1beta1.ClusterSpecWriteConnectionSecretToRef{
				Name: ptr.To(clusterSecret),
			},
		},
	}
}

func nodePool() containerv1beta1.NodePool {
	return containerv1beta1.NodePool{
		APIVersion: ptr.To(containerv1beta1.NodePoolAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.NodePoolKindNodePool),
		Metadata:   metadata("", "", composedBy(xrName), nil),
		Spec: &containerv1beta1.NodePoolSpec{
			ManagementPolicies: &[]containerv1beta1.NodePoolSpecManagementPoliciesItem{
				containerv1beta1.NodePoolSpecManagementPoliciesItemNodePoolSpecManagementPoliciesItem,
			},
			ForProvider: &containerv1beta1.NodePoolSpecForProvider{
				Location: ptr.To(region),
				Autoscaling: &containerv1beta1.NodePoolSpecForProviderAutoscaling{
					MaxNodeCount: ptr.To[float32](1),
					MinNodeCount: ptr.To[float32](1),
				},
				ClusterSelector: &containerv1beta1.NodePoolSpecForProviderClusterSelector{
					MatchControllerRef: ptr.To(true),
				},
				InitialNodeCount: ptr.To[float32](1),
				Management: &containerv1beta1.NodePoolSpecForProviderManagement{
					AutoRepair:  ptr.To(true),
					AutoUpgrade: ptr.To(true),
				},
				MaxPodsPerNode: ptr.To[float32](55),
				NodeConfig: &containerv1beta1.NodePoolSpecForProviderNodeConfig{
					DiskSizeGb:  ptr.To[float32](20),
					ImageType:   ptr.To("COS_CONTAINERD"),
					MachineType: ptr.To("e2-standard-2"),
					Metadata:    &map[string]string{"disable-legacy-endpoints": "true"},
					OauthScopes: &[]string{"https://www.googleapis.com/auth/cloud-platform"},
					Preemptible: ptr.To(true),
					ShieldedInstanceConfig: &containerv1beta1.NodePoolSpecForProviderNodeConfigShieldedInstanceConfig{
						EnableIntegrityMonitoring: ptr.To(true),
						EnableSecureBoot:          ptr.To(true),
					},
					ServiceAccount: ptr.To(saEmail),
					WorkloadMetadataConfig: &containerv1beta1.NodePoolSpecForProviderNodeConfigWorkloadMetadataConfig{
						Mode: ptr.To("GKE_METADATA"),
					},
				},
			},
			ProviderConfigRef: &containerv1beta1.NodePoolSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
	}
}

func helmProviderConfig() helmv1beta1.ProviderConfig {
	return helmv1beta1.ProviderConfig{
		APIVersion: ptr.To(helmv1beta1.ProviderConfigAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ProviderConfigKindProviderConfig),
		Metadata: metadata(xrName, namespace, composedBy(xrName),
			map[string]string{"crossplane.io/composition-resource-name": "providerConfigHelm"}),
		Spec: &helmv1beta1.ProviderConfigSpec{
			Credentials: &helmv1beta1.ProviderConfigSpecCredentials{
				SecretRef: &helmv1beta1.ProviderConfigSpecCredentialsSecretRef{
					Key:       ptr.To("kubeconfig"),
					Name:      ptr.To(clusterSecret),
					Namespace: ptr.To(namespace),
				},
				Source: ptr.To(helmv1beta1.ProviderConfigSpecCredentialsSourceSecret),
			},
			Identity: &helmv1beta1.ProviderConfigSpecIdentity{
				SecretRef: &helmv1beta1.ProviderConfigSpecIdentitySecretRef{
					Key:       ptr.To("private_key"),
					Name:      ptr.To(saKeySecret),
					Namespace: ptr.To(namespace),
				},
				Source: ptr.To(helmv1beta1.ProviderConfigSpecIdentitySourceSecret),
				Type:   ptr.To(helmv1beta1.ProviderConfigSpecIdentityTypeGoogleApplicationCredentials),
			},
		},
	}
}

func kubernetesProviderConfig() kubernetesv1alpha1.ProviderConfig {
	return kubernetesv1alpha1.ProviderConfig{
		APIVersion: ptr.To(kubernetesv1alpha1.ProviderConfigAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ProviderConfigKindProviderConfig),
		Metadata: metadata(xrName, namespace, composedBy(xrName),
			map[string]string{"crossplane.io/composition-resource-name": "providerConfigKubernetes"}),
		Spec: &kubernetesv1alpha1.ProviderConfigSpec{
			Credentials: &kubernetesv1alpha1.ProviderConfigSpecCredentials{
				SecretRef: &kubernetesv1alpha1.ProviderConfigSpecCredentialsSecretRef{
					Key:       ptr.To("kubeconfig"),
					Name:      ptr.To(clusterSecret),
					Namespace: ptr.To(namespace),
				},
				Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecCredentialsSourceSecret),
			},
			Identity: &kubernetesv1alpha1.ProviderConfigSpecIdentity{
				SecretRef: &kubernetesv1alpha1.ProviderConfigSpecIdentitySecretRef{
					Key:       ptr.To("private_key"),
					Name:      ptr.To(saKeySecret),
					Namespace: ptr.To(namespace),
				},
				Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecIdentitySourceSecret),
				Type:   ptr.To(kubernetesv1alpha1.ProviderConfigSpecIdentityTypeGoogleApplicationCredentials),
			},
		},
	}
}

func workloadIdentityObject() kubernetesv1alpha1.Object {
	name := xrName + "-workload-identity-settings"
	return kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata:   metadata(name, namespace, composedBy(xrName), nil),
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: &[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{
				kubernetesv1alpha1.ObjectSpecManagementPoliciesItemObjectSpecManagementPoliciesItemCreate,
				kubernetesv1alpha1.ObjectSpecManagementPoliciesItemObjectSpecManagementPoliciesItemObserve,
				kubernetesv1alpha1.ObjectSpecManagementPoliciesItemObjectSpecManagementPoliciesItemUpdate,
				kubernetesv1alpha1.ObjectSpecManagementPoliciesItemObjectSpecManagementPoliciesItemLateInitialize,
			},
			ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(xrName),
			},
			ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
				Manifest: &map[string]any{
					"apiVersion": "v1",
					"kind":       "ConfigMap",
					"metadata":   map[string]any{"name": name, "namespace": namespace},
					"data":       map[string]any{"gkeProject": project},
				},
			},
			Watch: ptr.To(false),
		},
	}
}

// connectionSecret is a plain map: the typed core Secret takes a different ObjectMeta than the other models.
func connectionSecret() map[string]any {
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": map[string]any{
			"name":        connSecret,
			"namespace":   namespace,
			"annotations": map[string]any{"crossplane.io/composition-resource-name": "connection-secret"},
			"labels":      map[string]any{"crossplane.io/composite": xrName},
		},
		"type": "connection.crossplane.io/v1alpha1",
	}
}

// observedResources are the provider-reported resources the render starts from. They carry the status the function
// reads: the service account's email, the cluster's project and the node pool's machine type. The managementPolicies
// and providerConfigRef the KCL models defaulted are set explicitly.
func observedResources() []any {
	return []any{
		observedServiceAccount(),
		observedCluster(),
		observedNodePool(),
	}
}

func observedServiceAccount() cloudplatformv1beta1.ServiceAccount {
	return cloudplatformv1beta1.ServiceAccount{
		APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKindServiceAccount),
		Metadata: metadata(xrName, namespace, nil,
			map[string]string{"crossplane.io/composition-resource-name": "serviceaccount"}),
		Spec: &cloudplatformv1beta1.ServiceAccountSpec{
			ForProvider: &cloudplatformv1beta1.ServiceAccountSpecForProvider{
				DisplayName: ptr.To("test-service-account"),
			},
			ManagementPolicies: &[]cloudplatformv1beta1.ServiceAccountSpecManagementPoliciesItem{
				cloudplatformv1beta1.ServiceAccountSpecManagementPoliciesItemServiceAccountSpecManagementPoliciesItem,
			},
			ProviderConfigRef: &cloudplatformv1beta1.ServiceAccountSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
		Status: &cloudplatformv1beta1.ServiceAccountStatus{
			AtProvider: &cloudplatformv1beta1.ServiceAccountStatusAtProvider{
				ID:    ptr.To("projects/" + project + "/serviceAccounts/" + saEmail),
				Email: ptr.To(saEmail),
			},
			Conditions: &[]cloudplatformv1beta1.ServiceAccountStatusConditionsItem{{
				Type:               ptr.To("Ready"),
				Status:             ptr.To("True"),
				LastTransitionTime: ptr.To(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
				Reason:             ptr.To("Available"),
			}},
		},
	}
}

func observedCluster() containerv1beta1.Cluster {
	return containerv1beta1.Cluster{
		APIVersion: ptr.To(containerv1beta1.ClusterAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.ClusterKindCluster),
		Metadata: metadata(xrName, namespace, nil,
			map[string]string{"crossplane.io/composition-resource-name": "gkecluster"}),
		Spec: &containerv1beta1.ClusterSpec{
			ForProvider: &containerv1beta1.ClusterSpecForProvider{
				Location: ptr.To(region),
			},
			ManagementPolicies: &[]containerv1beta1.ClusterSpecManagementPoliciesItem{
				containerv1beta1.ClusterSpecManagementPoliciesItemClusterSpecManagementPoliciesItem,
			},
			ProviderConfigRef: &containerv1beta1.ClusterSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
		Status: &containerv1beta1.ClusterStatus{
			AtProvider: &containerv1beta1.ClusterStatusAtProvider{
				Project: ptr.To(project),
			},
		},
	}
}

func observedNodePool() containerv1beta1.NodePool {
	return containerv1beta1.NodePool{
		APIVersion: ptr.To(containerv1beta1.NodePoolAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.NodePoolKindNodePool),
		Metadata: metadata(xrName, namespace, nil,
			map[string]string{"crossplane.io/composition-resource-name": "node-pool"}),
		Spec: &containerv1beta1.NodePoolSpec{
			ForProvider: &containerv1beta1.NodePoolSpecForProvider{
				Location: ptr.To(region),
			},
			ManagementPolicies: &[]containerv1beta1.NodePoolSpecManagementPoliciesItem{
				containerv1beta1.NodePoolSpecManagementPoliciesItemNodePoolSpecManagementPoliciesItem,
			},
			ProviderConfigRef: &containerv1beta1.NodePoolSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To("default"),
			},
		},
		Status: &containerv1beta1.NodePoolStatus{
			AtProvider: &containerv1beta1.NodePoolStatusAtProvider{
				NodeConfig: &containerv1beta1.NodePoolStatusAtProviderNodeConfig{
					MachineType: ptr.To("n2-standard-4"),
				},
			},
		},
	}
}
