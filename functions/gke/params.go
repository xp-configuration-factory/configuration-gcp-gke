package main

import (
	"strings"

	"github.com/crossplane/function-sdk-go/errors"

	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

// The composition resource names this function emits.
const (
	keyServiceAccount          = "serviceaccount"
	keyServiceAccountKey       = "serviceaccountkey"
	keyProjectIAMMember        = "projectiammember"
	keyCluster                 = "gkecluster"
	keyNodePool                = "node-pool"
	keyProviderConfigHelm      = "providerConfigHelm"
	keyProviderConfigK8s       = "providerConfigKubernetes"
	keyWorkloadIdentitySetting = "workloadIdentitySettings"
	keyConnectionSecret        = "connection-secret"
)

const (
	defaultProviderConfigName = "default"
	defaultDiskSizeGb         = 20
	latestVersion             = "latest"
)

// parameters are the XR's spec.parameters, validated and defaulted.
type parameters struct {
	id                 string
	project            string
	region             string
	providerConfigName string
	managementPolicies []string
	version            string // empty when unset
	workloadIdentity   bool
	nodeCount          int
	instanceType       string // empty when unset
	diskSizeGb         int
}

// connectionName is the name of a connection secret for a composed resource.
func (p *parameters) connectionName(suffix string) string { return p.id + "-" + suffix }

func parseParameters(xr *platformgcpv1alpha1.GKE) (*parameters, error) {
	var in platformgcpv1alpha1.GKESpecParameters
	if xr.Spec != nil && xr.Spec.Parameters != nil {
		in = *xr.Spec.Parameters
	}
	p := &parameters{
		providerConfigName: defaultProviderConfigName,
		workloadIdentity:   true,
		diskSizeGb:         defaultDiskSizeGb,
	}
	var missing []string
	if in.ID == nil {
		missing = append(missing, "id")
	} else {
		p.id = *in.ID
	}
	if in.Region == nil {
		missing = append(missing, "region")
	} else {
		p.region = *in.Region
	}
	if in.Nodes == nil || in.Nodes.Count == nil {
		missing = append(missing, "nodes.count")
	}
	if len(missing) > 0 {
		return nil, errors.New("spec.parameters." + strings.Join(missing, ", spec.parameters.") + " is required")
	}
	p.nodeCount = *in.Nodes.Count

	if in.Project != nil {
		p.project = *in.Project
	}
	if in.ProviderConfigName != nil && *in.ProviderConfigName != "" {
		p.providerConfigName = *in.ProviderConfigName
	}
	if in.ManagementPolicies != nil {
		for _, m := range *in.ManagementPolicies {
			p.managementPolicies = append(p.managementPolicies, string(m))
		}
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{"*"}
	}
	if in.Version != nil {
		p.version = string(*in.Version)
	}
	if in.WorkloadIdentity != nil && in.WorkloadIdentity.Enabled != nil {
		p.workloadIdentity = *in.WorkloadIdentity.Enabled
	}
	if in.Nodes.InstanceType != nil {
		p.instanceType = *in.Nodes.InstanceType
	}
	if in.Nodes.DiskSizeGb != nil && *in.Nodes.DiskSizeGb != 0 {
		p.diskSizeGb = *in.Nodes.DiskSizeGb
	}
	return p, nil
}
