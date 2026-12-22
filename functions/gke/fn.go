package main

import (
	"context"
	"encoding/json"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
	"github.com/crossplane/function-sdk-go/response"

	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

// Function composes a GKE cluster, its node pool, its service account and the
// provider configurations that deploy into the cluster.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction composes the resources of a GKE XR and surfaces the cluster's
// details in the XR's status.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())
	rsp := response.To(req, response.DefaultTTL)

	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composite resource"))
		return rsp, nil
	}
	var xr platformgcpv1alpha1.GKE
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot convert composite resource"))
		return rsp, nil
	}
	p, err := parseParameters(&xr)
	if err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}

	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composed resources"))
		return rsp, nil
	}
	desired, err := request.GetDesiredComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get desired composed resources"))
		return rsp, nil
	}

	st := observe(p, oxr.Resource.GetName(), oxr.Resource.GetNamespace(), observed)

	// The service account and its key come first. The rest needs the service
	// account's email, so it waits until the service account is ready.
	type entry struct {
		key   resource.Name
		model any
		opts  []option
	}
	entries := []entry{
		{keyServiceAccount, serviceAccount(p), []option{withProvider(p)}},
		{keyServiceAccountKey, serviceAccountKey(p), []option{withProvider(p)}},
	}
	if st.composeCluster() {
		entries = append(entries,
			entry{keyProjectIAMMember, projectIAMMember(p, st), []option{withProvider(p)}},
			entry{keyCluster, cluster(p, st), []option{withProvider(p)}},
			entry{keyNodePool, nodePool(p, st), []option{withProvider(p)}},
			entry{keyProviderConfigHelm, providerConfigHelm(p, st), []option{ready}},
			entry{keyProviderConfigK8s, providerConfigKubernetes(p, st), []option{ready}},
			entry{keyWorkloadIdentitySetting, workloadIdentitySettings(p, st), nil},
			entry{keyConnectionSecret, connectionSecret(st), nil},
		)
	}
	for _, e := range entries {
		if err := addDesired(desired, e.key, e.model, e.opts...); err != nil {
			response.Fatal(rsp, err)
			return rsp, nil
		}
	}
	for name, u := range usages(observed) {
		if err := addDesired(desired, name, u); err != nil {
			response.Fatal(rsp, err)
			return rsp, nil
		}
	}
	if err := response.SetDesiredComposedResources(rsp, desired); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot set desired composed resources"))
		return rsp, nil
	}

	if err := f.setStatus(req, rsp, oxr, p, st); err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}
	return rsp, nil
}

// setStatus surfaces the resolved project, workload pool, kubeconfig secret
// and running machine type in status.gke, so that compositions of other
// configurations can read them from the XR instead of composing observe-only
// resources of their own.
func (f *Function) setStatus(req *fnv1.RunFunctionRequest, rsp *fnv1.RunFunctionResponse, oxr *resource.Composite, p *parameters, st *observedState) error {
	dxr, err := request.GetDesiredCompositeResource(req)
	if err != nil {
		return errors.Wrap(err, "cannot get desired composite resource")
	}
	gke := map[string]any{
		"clusterName":  st.clusterName,
		"project":      st.projectID,
		"workloadPool": st.workloadPool(),
		"kubeconfigSecretRef": map[string]any{
			"name":      st.connectionSecretName(),
			"namespace": st.namespace,
			"key":       "kubeconfig",
		},
	}
	nodePool := map[string]any{}
	if st.nodePoolMachineType != "" {
		nodePool["instanceType"] = st.nodePoolMachineType
	}
	gke["nodePool"] = nodePool
	for path, v := range map[string]any{
		"apiVersion":    oxr.Resource.GetAPIVersion(),
		"kind":          oxr.Resource.GetKind(),
		"metadata.name": st.name,
		"status.gke":    gke,
	} {
		if err := dxr.Resource.SetValue(path, v); err != nil {
			return errors.Wrapf(err, "cannot set %s", path)
		}
	}
	if st.namespace != "" {
		if err := dxr.Resource.SetValue("metadata.namespace", st.namespace); err != nil {
			return errors.Wrap(err, "cannot set metadata.namespace")
		}
	}
	if err := response.SetDesiredCompositeResource(rsp, dxr); err != nil {
		return errors.Wrap(err, "cannot set desired composite resource")
	}
	return nil
}

// option adjusts a composed resource after its model is converted.
type option func(*resource.DesiredComposed) error

// ready marks the resource ready without waiting for function-auto-ready.
func ready(d *resource.DesiredComposed) error {
	d.Ready = resource.ReadyTrue
	return nil
}

// withProvider sets the spec fields every managed resource of this XR shares:
// its management policies and its provider configuration. The models give
// each kind its own type for them, so they are set on the converted resource.
func withProvider(p *parameters) option {
	return func(d *resource.DesiredComposed) error {
		policies := make([]any, len(p.managementPolicies))
		for i, m := range p.managementPolicies {
			policies[i] = m
		}
		if err := d.Resource.SetValue("spec.managementPolicies", policies); err != nil {
			return err
		}
		return d.Resource.SetValue("spec.providerConfigRef", map[string]any{
			"kind": "ProviderConfig",
			"name": p.providerConfigName,
		})
	}
}

// addDesired stores a typed model under a composition resource name. The
// generated models are not runtime.Objects, so composed.From and
// resource.AsStruct do not accept them: round-trip through JSON instead.
func addDesired(desired map[resource.Name]*resource.DesiredComposed, name resource.Name, model any, opts ...option) error {
	c := composed.New()
	if err := convertViaJSON(c, model); err != nil {
		return errors.Wrapf(err, "cannot convert %s", name)
	}
	d := &resource.DesiredComposed{Resource: c}
	for _, o := range opts {
		if err := o(d); err != nil {
			return errors.Wrapf(err, "cannot set the shared spec fields of %s", name)
		}
	}
	desired[name] = d
	return nil
}

// convertViaJSON converts between the generated models, which are not
// runtime.Objects, and the SDK's resource types.
func convertViaJSON(to, from any) error {
	bs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(bs, to)
}
