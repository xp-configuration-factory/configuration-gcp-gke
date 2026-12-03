package main

import (
	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metacorev1 "dev.upbound.io/models/io/k8s/core/meta/v1"
	corev1 "dev.upbound.io/models/io/k8s/core/v1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	cloudplatformv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/cloudplatform/v1beta1"
	containerv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/container/v1beta1"
)

const (
	externalNameAnnKey = "crossplane.io/external-name"
	networkIDLabel     = "networks.gcp.platform.upbound.io/network-id"
	compositeLabel     = "crossplane.io/composite"

	nodePoolOAuthScope = "https://www.googleapis.com/auth/cloud-platform"
)

// externalName is the metadata of a managed resource that adopts the GCP
// resource named after the XR's id. Crossplane adds the
// composition-resource-name annotation from the desired resources' keys.
func (p *parameters) externalName() *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Annotations: &map[string]string{externalNameAnnKey: p.id}}
}

func (p *parameters) networkSelector() *map[string]string {
	return &map[string]string{networkIDLabel: p.id}
}

func serviceAccount(p *parameters) *cloudplatformv1beta1.ServiceAccount {
	return &cloudplatformv1beta1.ServiceAccount{
		APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKindServiceAccount),
		Metadata:   p.externalName(),
		Spec: &cloudplatformv1beta1.ServiceAccountSpec{
			ForProvider: &cloudplatformv1beta1.ServiceAccountSpecForProvider{
				DisplayName: ptr.To(p.id),
			},
		},
	}
}

func serviceAccountKey(p *parameters) *cloudplatformv1beta1.ServiceAccountKey {
	return &cloudplatformv1beta1.ServiceAccountKey{
		APIVersion: ptr.To(cloudplatformv1beta1.ServiceAccountKeyAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ServiceAccountKeyKindServiceAccountKey),
		Spec: &cloudplatformv1beta1.ServiceAccountKeySpec{
			ForProvider: &cloudplatformv1beta1.ServiceAccountKeySpecForProvider{
				ServiceAccountIDSelector: &cloudplatformv1beta1.ServiceAccountKeySpecForProviderServiceAccountIDSelector{
					MatchControllerRef: ptr.To(true),
				},
			},
			WriteConnectionSecretToRef: &cloudplatformv1beta1.ServiceAccountKeySpecWriteConnectionSecretToRef{
				Name: ptr.To(p.connectionName("sakey")),
			},
		},
	}
}

func projectIAMMember(p *parameters, st *observedState) *cloudplatformv1beta1.ProjectIAMMember {
	return &cloudplatformv1beta1.ProjectIAMMember{
		APIVersion: ptr.To(cloudplatformv1beta1.ProjectIAMMemberAPIVersioncloudplatformGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(cloudplatformv1beta1.ProjectIAMMemberKindProjectIAMMember),
		Metadata:   p.externalName(),
		Spec: &cloudplatformv1beta1.ProjectIAMMemberSpec{
			ForProvider: &cloudplatformv1beta1.ProjectIAMMemberSpecForProvider{
				Role:    ptr.To("roles/container.admin"),
				Member:  ptr.To("serviceAccount:" + st.serviceAccountEmail),
				Project: ptr.To(st.projectID),
			},
		},
	}
}

func cluster(p *parameters, st *observedState) *containerv1beta1.Cluster {
	fp := &containerv1beta1.ClusterSpecForProvider{
		Location:                  ptr.To(p.region),
		DeletionProtection:        ptr.To(false),
		EnableIntranodeVisibility: ptr.To(true),
		InitialNodeCount:          ptr.To[float32](1),
		IPAllocationPolicy: &containerv1beta1.ClusterSpecForProviderIPAllocationPolicy{
			ClusterSecondaryRangeName:  ptr.To("pods"),
			ServicesSecondaryRangeName: ptr.To("services"),
		},
		LoggingService:    ptr.To("logging.googleapis.com/kubernetes"),
		MonitoringService: ptr.To("monitoring.googleapis.com/kubernetes"),
		NetworkSelector:   &containerv1beta1.ClusterSpecForProviderNetworkSelector{MatchLabels: p.networkSelector()},
		SubnetworkSelector: &containerv1beta1.ClusterSpecForProviderSubnetworkSelector{
			MatchLabels: p.networkSelector(),
		},
		NodeConfig: &containerv1beta1.ClusterSpecForProviderNodeConfig{
			ServiceAccount: ptr.To(st.serviceAccountEmail),
		},
	}
	if p.version != "" && p.version != latestVersion {
		fp.NodeVersion = ptr.To(p.version)
		fp.MinMasterVersion = ptr.To(p.version)
	}
	if p.workloadIdentity {
		fp.WorkloadIdentityConfig = &containerv1beta1.ClusterSpecForProviderWorkloadIdentityConfig{
			WorkloadPool: ptr.To(st.workloadPool()),
		}
	}
	return &containerv1beta1.Cluster{
		APIVersion: ptr.To(containerv1beta1.ClusterAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.ClusterKindCluster),
		Spec: &containerv1beta1.ClusterSpec{
			ForProvider: fp,
			WriteConnectionSecretToRef: &containerv1beta1.ClusterSpecWriteConnectionSecretToRef{
				Name: ptr.To(p.connectionName("gkecluster")),
			},
		},
	}
}

func nodePool(p *parameters, st *observedState) *containerv1beta1.NodePool {
	count := ptr.To(float32(p.nodeCount))
	nc := &containerv1beta1.NodePoolSpecForProviderNodeConfig{
		DiskSizeGb:  ptr.To(float32(p.diskSizeGb)),
		ImageType:   ptr.To("COS_CONTAINERD"),
		Metadata:    &map[string]string{"disable-legacy-endpoints": "true"},
		OauthScopes: &[]string{nodePoolOAuthScope},
		Preemptible: ptr.To(true),
		ShieldedInstanceConfig: &containerv1beta1.NodePoolSpecForProviderNodeConfigShieldedInstanceConfig{
			EnableIntegrityMonitoring: ptr.To(true),
			EnableSecureBoot:          ptr.To(true),
		},
		ServiceAccount: ptr.To(st.serviceAccountEmail),
	}
	if p.instanceType != "" {
		nc.MachineType = ptr.To(p.instanceType)
	}
	if p.workloadIdentity {
		nc.WorkloadMetadataConfig = &containerv1beta1.NodePoolSpecForProviderNodeConfigWorkloadMetadataConfig{
			Mode: ptr.To("GKE_METADATA"),
		}
	}
	return &containerv1beta1.NodePool{
		APIVersion: ptr.To(containerv1beta1.NodePoolAPIVersioncontainerGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(containerv1beta1.NodePoolKindNodePool),
		Spec: &containerv1beta1.NodePoolSpec{
			ForProvider: &containerv1beta1.NodePoolSpecForProvider{
				Location:         ptr.To(p.region),
				Autoscaling:      &containerv1beta1.NodePoolSpecForProviderAutoscaling{MaxNodeCount: count, MinNodeCount: count},
				ClusterSelector:  &containerv1beta1.NodePoolSpecForProviderClusterSelector{MatchControllerRef: ptr.To(true)},
				InitialNodeCount: count,
				Management: &containerv1beta1.NodePoolSpecForProviderManagement{
					AutoRepair:  ptr.To(true),
					AutoUpgrade: ptr.To(true),
				},
				MaxPodsPerNode: ptr.To[float32](55),
				NodeConfig:     nc,
			},
		},
	}
}

// providerConfigMeta is the metadata of the ProviderConfigs the XR composes
// for the new cluster: named after the XR's id, in the XR's namespace.
func (p *parameters) providerConfigMeta(st *observedState) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Name: ptr.To(p.id), Namespace: ptr.To(st.namespace)}
}

func providerConfigHelm(p *parameters, st *observedState) *helmv1beta1.ProviderConfig {
	return &helmv1beta1.ProviderConfig{
		APIVersion: ptr.To(helmv1beta1.ProviderConfigAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ProviderConfigKindProviderConfig),
		Metadata:   p.providerConfigMeta(st),
		Spec: &helmv1beta1.ProviderConfigSpec{
			Credentials: &helmv1beta1.ProviderConfigSpecCredentials{
				SecretRef: &helmv1beta1.ProviderConfigSpecCredentialsSecretRef{
					Key:       ptr.To("kubeconfig"),
					Name:      ptr.To(p.connectionName("gkecluster")),
					Namespace: ptr.To(st.namespace),
				},
				Source: ptr.To(helmv1beta1.ProviderConfigSpecCredentialsSourceSecret),
			},
			Identity: &helmv1beta1.ProviderConfigSpecIdentity{
				SecretRef: &helmv1beta1.ProviderConfigSpecIdentitySecretRef{
					Key:       ptr.To("private_key"),
					Name:      ptr.To(p.connectionName("sakey")),
					Namespace: ptr.To(st.namespace),
				},
				Source: ptr.To(helmv1beta1.ProviderConfigSpecIdentitySourceSecret),
				Type:   ptr.To(helmv1beta1.ProviderConfigSpecIdentityTypeGoogleApplicationCredentials),
			},
		},
	}
}

func providerConfigKubernetes(p *parameters, st *observedState) *kubernetesv1alpha1.ProviderConfig {
	return &kubernetesv1alpha1.ProviderConfig{
		APIVersion: ptr.To(kubernetesv1alpha1.ProviderConfigAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ProviderConfigKindProviderConfig),
		Metadata:   p.providerConfigMeta(st),
		Spec: &kubernetesv1alpha1.ProviderConfigSpec{
			Credentials: &kubernetesv1alpha1.ProviderConfigSpecCredentials{
				SecretRef: &kubernetesv1alpha1.ProviderConfigSpecCredentialsSecretRef{
					Key:       ptr.To("kubeconfig"),
					Name:      ptr.To(p.connectionName("gkecluster")),
					Namespace: ptr.To(st.namespace),
				},
				Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecCredentialsSourceSecret),
			},
			Identity: &kubernetesv1alpha1.ProviderConfigSpecIdentity{
				SecretRef: &kubernetesv1alpha1.ProviderConfigSpecIdentitySecretRef{
					Key:       ptr.To("private_key"),
					Name:      ptr.To(p.connectionName("sakey")),
					Namespace: ptr.To(st.namespace),
				},
				Source: ptr.To(kubernetesv1alpha1.ProviderConfigSpecIdentitySourceSecret),
				Type:   ptr.To(kubernetesv1alpha1.ProviderConfigSpecIdentityTypeGoogleApplicationCredentials),
			},
		},
	}
}

func (p *parameters) workloadIdentitySettingsName() string {
	return p.id + "-workload-identity-settings"
}

// workloadIdentitySettings is a ConfigMap in the new cluster that tells
// workloads which GCP project the cluster lives in.
func workloadIdentitySettings(p *parameters, st *observedState) *kubernetesv1alpha1.Object {
	data := map[string]any{}
	if st.projectID != "" {
		data["gkeProject"] = st.projectID
	}
	policies := []kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{"Create", "Observe", "Update", "LateInitialize"}
	return &kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To(p.workloadIdentitySettingsName()),
			Namespace: ptr.To(st.namespace),
		},
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: &policies,
			Watch:              ptr.To(false),
			ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.id),
			},
			ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
				Manifest: &map[string]interface{}{
					"apiVersion": "v1",
					"kind":       "ConfigMap",
					"metadata": map[string]any{
						"name":      p.workloadIdentitySettingsName(),
						"namespace": "default",
					},
					"data": data,
				},
			},
		},
	}
}

// connectionSecret carries the cluster's kubeconfig, as the cluster's
// connection details report it, once the cluster is observed.
func connectionSecret(st *observedState) *corev1.Secret {
	data := map[string][]byte{}
	if st.clusterObserved {
		// An absent detail is an empty value, not a null.
		data["kubeconfig"] = append([]byte{}, st.kubeconfig...)
	}
	return &corev1.Secret{
		APIVersion: ptr.To(corev1.SecretAPIVersion("v1")),
		Kind:       ptr.To(corev1.SecretKind("Secret")),
		Metadata: &metacorev1.ObjectMeta{
			Name:      ptr.To(st.connectionSecretName()),
			Namespace: ptr.To(st.namespace),
			Labels:    &map[string]string{compositeLabel: st.name},
		},
		Type: ptr.To("connection.crossplane.io/v1alpha1"),
		Data: &data,
	}
}
