package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

const (
	saEmail = "sa@proj.iam.gserviceaccount.com"
	saID    = "projects/proj/serviceAccounts/" + saEmail
)

func xrJSON(params string) string {
	return `{"apiVersion":"gcp.platform.upbound.io/v1alpha1","kind":"GKE","metadata":{"name":"xr","namespace":"ns"},"spec":{"parameters":` + params + `}}`
}

const baseParams = `{"id":"gke","project":"proj","region":"us-west2","version":"1.34","nodes":{"count":2,"instanceType":"e2-standard-2","diskSizeGb":30}}`

func observedSA(ready bool) string {
	status := "False"
	if ready {
		status = "True"
	}
	return `{"status":{"atProvider":{"id":"` + saID + `","email":"` + saEmail + `"},"conditions":[{"type":"Ready","status":"` + status + `"}]}}`
}

func run(t *testing.T, xr string, observed map[string]*fnv1.Resource) *fnv1.RunFunctionResponse {
	t.Helper()
	req := &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{
			Composite: &fnv1.Resource{Resource: resource.MustStructJSON(xr)},
			Resources: observed,
		},
	}
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

func names(rsp *fnv1.RunFunctionResponse) []string {
	var got []string
	for n := range rsp.GetDesired().GetResources() {
		got = append(got, n)
	}
	slices.Sort(got)
	return got
}

// at reads a nested value of a desired resource.
func at(t *testing.T, rsp *fnv1.RunFunctionResponse, name string, path ...string) any {
	t.Helper()
	r, ok := rsp.GetDesired().GetResources()[name]
	if !ok {
		t.Fatalf("%s: not composed", name)
	}
	return dig(r.GetResource().AsMap(), path...)
}

func dig(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func status(t *testing.T, rsp *fnv1.RunFunctionResponse) map[string]any {
	t.Helper()
	g, _ := dig(rsp.GetDesired().GetComposite().GetResource().AsMap(), "status", "gke").(map[string]any)
	if g == nil {
		t.Fatal("status.gke: not set")
	}
	return g
}

func TestFirstReconcile(t *testing.T) {
	rsp := run(t, xrJSON(baseParams), nil)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	if diff := cmp.Diff([]string{keyServiceAccount, keyServiceAccountKey}, names(rsp)); diff != "" {
		t.Errorf("desired resources (-want +got):\n%s", diff)
	}
	if got := at(t, rsp, keyServiceAccount, "metadata", "annotations", externalNameAnnKey); got != "gke" {
		t.Errorf("service account external name: got %v", got)
	}
	if got := at(t, rsp, keyServiceAccountKey, "spec", "writeConnectionSecretToRef", "name"); got != "gke-sakey" {
		t.Errorf("service account key secret: got %v", got)
	}
	for _, n := range names(rsp) {
		if got := at(t, rsp, n, "spec", "providerConfigRef", "name"); got != "default" {
			t.Errorf("%s: providerConfigRef.name: got %v", n, got)
		}
		if diff := cmp.Diff([]any{"*"}, at(t, rsp, n, "spec", "managementPolicies")); diff != "" {
			t.Errorf("%s: managementPolicies (-want +got):\n%s", n, diff)
		}
	}
	want := map[string]any{
		"clusterName":  "gke",
		"project":      "proj",
		"workloadPool": "proj.svc.id.goog",
		"kubeconfigSecretRef": map[string]any{
			"name": "xr-connection", "namespace": "ns", "key": "kubeconfig",
		},
		"nodePool": map[string]any{"instanceType": "e2-standard-2"},
	}
	if diff := cmp.Diff(want, status(t, rsp)); diff != "" {
		t.Errorf("status.gke (-want +got):\n%s", diff)
	}
}

func TestServiceAccountNotReady(t *testing.T) {
	rsp := run(t, xrJSON(baseParams), map[string]*fnv1.Resource{
		keyServiceAccount: {Resource: resource.MustStructJSON(observedSA(false))},
	})
	if diff := cmp.Diff([]string{keyServiceAccount, keyServiceAccountKey}, names(rsp)); diff != "" {
		t.Errorf("desired resources (-want +got):\n%s", diff)
	}
}

func TestServiceAccountReady(t *testing.T) {
	rsp := run(t, xrJSON(`{"id":"gke","project":"proj","region":"us-west2","version":"1.34","providerConfigName":"other","managementPolicies":["Observe"],"nodes":{"count":2,"instanceType":"e2-standard-2"}}`), map[string]*fnv1.Resource{
		keyServiceAccount: {Resource: resource.MustStructJSON(observedSA(true))},
	})
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	wantNames := []string{
		keyConnectionSecret, keyCluster, keyNodePool, keyProjectIAMMember, keyProviderConfigHelm,
		keyProviderConfigK8s, keyServiceAccount, keyServiceAccountKey, keyWorkloadIdentitySetting,
	}
	slices.Sort(wantNames)
	if diff := cmp.Diff(wantNames, names(rsp)); diff != "" {
		t.Fatalf("desired resources (-want +got):\n%s", diff)
	}

	// Managed resources carry the XR's provider config and management policies.
	for _, n := range []string{keyServiceAccount, keyServiceAccountKey, keyProjectIAMMember, keyCluster, keyNodePool} {
		if got := at(t, rsp, n, "spec", "providerConfigRef", "name"); got != "other" {
			t.Errorf("%s: providerConfigRef.name: got %v", n, got)
		}
		if diff := cmp.Diff([]any{"Observe"}, at(t, rsp, n, "spec", "managementPolicies")); diff != "" {
			t.Errorf("%s: managementPolicies (-want +got):\n%s", n, diff)
		}
	}
	// The composed Kubernetes and Helm resources do not.
	for _, n := range []string{keyProviderConfigHelm, keyProviderConfigK8s} {
		if got := at(t, rsp, n, "spec", "providerConfigRef"); got != nil {
			t.Errorf("%s: providerConfigRef: got %v, want none", n, got)
		}
	}

	if got := at(t, rsp, keyProjectIAMMember, "spec", "forProvider", "member"); got != "serviceAccount:"+saEmail {
		t.Errorf("member: got %v", got)
	}
	if got := at(t, rsp, keyProjectIAMMember, "metadata", "annotations", externalNameAnnKey); got != "gke" {
		t.Errorf("project IAM member external name: got %v", got)
	}
	if got := at(t, rsp, keyCluster, "spec", "forProvider", "workloadIdentityConfig", "workloadPool"); got != "proj.svc.id.goog" {
		t.Errorf("workloadPool: got %v", got)
	}
	if got := at(t, rsp, keyCluster, "spec", "forProvider", "minMasterVersion"); got != "1.34" {
		t.Errorf("minMasterVersion: got %v", got)
	}
	if diff := cmp.Diff(map[string]any{networkIDLabel: "gke"}, at(t, rsp, keyCluster, "spec", "forProvider", "networkSelector", "matchLabels")); diff != "" {
		t.Errorf("networkSelector (-want +got):\n%s", diff)
	}
	if got := at(t, rsp, keyCluster, "spec", "writeConnectionSecretToRef", "name"); got != "gke-gkecluster" {
		t.Errorf("cluster connection secret: got %v", got)
	}
	// diskSizeGb defaults to 20.
	if got := at(t, rsp, keyNodePool, "spec", "forProvider", "nodeConfig", "diskSizeGb"); got != float64(20) {
		t.Errorf("diskSizeGb: got %v", got)
	}
	if got := at(t, rsp, keyNodePool, "spec", "forProvider", "autoscaling", "maxNodeCount"); got != float64(2) {
		t.Errorf("maxNodeCount: got %v", got)
	}
	if got := at(t, rsp, keyNodePool, "spec", "forProvider", "nodeConfig", "workloadMetadataConfig", "mode"); got != "GKE_METADATA" {
		t.Errorf("workloadMetadataConfig.mode: got %v", got)
	}

	// Only the two provider configs are marked ready; the rest is left to function-auto-ready.
	for n, r := range rsp.GetDesired().GetResources() {
		want := fnv1.Ready_READY_UNSPECIFIED
		if n == keyProviderConfigHelm || n == keyProviderConfigK8s {
			want = fnv1.Ready_READY_TRUE
		}
		if r.GetReady() != want {
			t.Errorf("%s: ready: got %v, want %v", n, r.GetReady(), want)
		}
	}
	for _, n := range []string{keyProviderConfigHelm, keyProviderConfigK8s} {
		if got := at(t, rsp, n, "metadata", "name"); got != "gke" {
			t.Errorf("%s: name: got %v", n, got)
		}
		if got := at(t, rsp, n, "metadata", "namespace"); got != "ns" {
			t.Errorf("%s: namespace: got %v", n, got)
		}
		if got := at(t, rsp, n, "spec", "credentials", "secretRef", "name"); got != "gke-gkecluster" {
			t.Errorf("%s: credentials secret: got %v", n, got)
		}
		if got := at(t, rsp, n, "spec", "identity", "secretRef", "name"); got != "gke-sakey" {
			t.Errorf("%s: identity secret: got %v", n, got)
		}
	}

	obj := keyWorkloadIdentitySetting
	if got := at(t, rsp, obj, "metadata", "name"); got != "gke-workload-identity-settings" {
		t.Errorf("settings name: got %v", got)
	}
	if got := at(t, rsp, obj, "spec", "watch"); got != false {
		t.Errorf("settings watch: got %v", got)
	}
	if got := at(t, rsp, obj, "spec", "providerConfigRef", "name"); got != "gke" {
		t.Errorf("settings providerConfigRef: got %v", got)
	}
	if diff := cmp.Diff(map[string]any{"gkeProject": "proj"}, at(t, rsp, obj, "spec", "forProvider", "manifest", "data")); diff != "" {
		t.Errorf("settings data (-want +got):\n%s", diff)
	}

	// No cluster is observed yet: the connection secret carries no data.
	if diff := cmp.Diff(map[string]any{}, at(t, rsp, keyConnectionSecret, "data")); diff != "" {
		t.Errorf("connection secret data (-want +got):\n%s", diff)
	}
	if got := at(t, rsp, keyConnectionSecret, "metadata", "name"); got != "xr-connection" {
		t.Errorf("connection secret name: got %v", got)
	}
	if got := at(t, rsp, keyConnectionSecret, "metadata", "labels", compositeLabel); got != "xr" {
		t.Errorf("connection secret label: got %v", got)
	}
	if got := at(t, rsp, keyConnectionSecret, "type"); got != "connection.crossplane.io/v1alpha1" {
		t.Errorf("connection secret type: got %v", got)
	}
}

func TestOptions(t *testing.T) {
	cases := map[string]struct {
		params string
		check  func(t *testing.T, rsp *fnv1.RunFunctionResponse)
	}{
		"LatestVersionPinsNothing": {
			params: `{"id":"gke","project":"proj","region":"r","version":"latest","nodes":{"count":1}}`,
			check: func(t *testing.T, rsp *fnv1.RunFunctionResponse) {
				for _, f := range []string{"nodeVersion", "minMasterVersion"} {
					if got := at(t, rsp, keyCluster, "spec", "forProvider", f); got != nil {
						t.Errorf("%s: got %v, want unset", f, got)
					}
				}
			},
		},
		"WorkloadIdentityDisabled": {
			params: `{"id":"gke","project":"proj","region":"r","workloadIdentity":{"enabled":false},"nodes":{"count":1}}`,
			check: func(t *testing.T, rsp *fnv1.RunFunctionResponse) {
				if got := at(t, rsp, keyCluster, "spec", "forProvider", "workloadIdentityConfig"); got != nil {
					t.Errorf("workloadIdentityConfig: got %v, want unset", got)
				}
				if got := at(t, rsp, keyNodePool, "spec", "forProvider", "nodeConfig", "workloadMetadataConfig"); got != nil {
					t.Errorf("workloadMetadataConfig: got %v, want unset", got)
				}
			},
		},
		"ProjectDerivedFromServiceAccount": {
			params: `{"id":"gke","region":"r","nodes":{"count":1}}`,
			check: func(t *testing.T, rsp *fnv1.RunFunctionResponse) {
				if got := at(t, rsp, keyProjectIAMMember, "spec", "forProvider", "project"); got != "proj" {
					t.Errorf("project: got %v", got)
				}
				if got := status(t, rsp)["project"]; got != "proj" {
					t.Errorf("status project: got %v", got)
				}
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(tc.params), map[string]*fnv1.Resource{
				keyServiceAccount: {Resource: resource.MustStructJSON(observedSA(true))},
			})
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			tc.check(t, rsp)
		})
	}
}

func TestProjectFromCluster(t *testing.T) {
	rsp := run(t, xrJSON(`{"id":"gke","region":"r","nodes":{"count":1}}`), map[string]*fnv1.Resource{
		keyCluster: {Resource: resource.MustStructJSON(`{"metadata":{"name":"gke-abc"},"status":{"atProvider":{"project":"cluster-proj"}}}`)},
	})
	got := status(t, rsp)
	if got["project"] != "cluster-proj" || got["workloadPool"] != "cluster-proj.svc.id.goog" || got["clusterName"] != "gke-abc" {
		t.Errorf("status.gke: got %v", got)
	}
}

func TestStatusMachineType(t *testing.T) {
	cases := map[string]string{
		"Object": `{"status":{"atProvider":{"nodeConfig":{"machineType":"n2-standard-4"}}}}`,
		"List":   `{"status":{"atProvider":{"nodeConfig":[{"machineType":"n2-standard-4"}]}}}`,
	}
	for name, np := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(baseParams), map[string]*fnv1.Resource{
				keyNodePool: {Resource: resource.MustStructJSON(np)},
			})
			if diff := cmp.Diff(map[string]any{"instanceType": "n2-standard-4"}, status(t, rsp)["nodePool"]); diff != "" {
				t.Errorf("status.gke.nodePool (-want +got):\n%s", diff)
			}
		})
	}
}

func TestConnectionSecretCarriesKubeconfig(t *testing.T) {
	req := &fnv1.RunFunctionRequest{Observed: &fnv1.State{
		Composite: &fnv1.Resource{Resource: resource.MustStructJSON(xrJSON(baseParams))},
		Resources: map[string]*fnv1.Resource{
			keyServiceAccount: {Resource: resource.MustStructJSON(observedSA(true))},
			keyCluster: {
				Resource:          resource.MustStructJSON(`{"status":{"atProvider":{"project":"proj"}}}`),
				ConnectionDetails: map[string][]byte{"kubeconfig": []byte("kc")},
			},
		},
	}}
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	// Secret data is base64 on the wire: "a2M=" is "kc".
	if diff := cmp.Diff(map[string]any{"kubeconfig": "a2M="}, at(t, rsp, keyConnectionSecret, "data")); diff != "" {
		t.Errorf("connection secret data (-want +got):\n%s", diff)
	}
}

func TestRequiredParameters(t *testing.T) {
	cases := map[string]struct{ params, want string }{
		"ID":     {`{"region":"r","nodes":{"count":1}}`, "spec.parameters.id is required"},
		"Region": {`{"id":"x","nodes":{"count":1}}`, "spec.parameters.region is required"},
		"Nodes":  {`{"id":"x","region":"r"}`, "spec.parameters.nodes.count is required"},
		"All":    {`{}`, "spec.parameters.id, spec.parameters.region, spec.parameters.nodes.count is required"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(tc.params), nil)
			if diff := cmp.Diff([]string{tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if n := len(rsp.GetDesired().GetResources()); n != 0 {
				t.Errorf("desired resources: want none, got %d", n)
			}
		})
	}
}

func observedNamed(name string) *fnv1.Resource {
	return &fnv1.Resource{Resource: resource.MustStructJSON(`{"metadata":{"name":"` + name + `"}}`)}
}

func TestDeletionOrderingUsages(t *testing.T) {
	// Every resource a Usage refers to is observed, each under its own name.
	observed := map[string]*fnv1.Resource{
		keyServiceAccount: {Resource: resource.MustStructJSON(`{"metadata":{"name":"obs-serviceaccount"},"status":{"atProvider":{"id":"` + saID + `","email":"` + saEmail + `"},"conditions":[{"type":"Ready","status":"True"}]}}`)},
	}
	for _, k := range []string{keyCluster, keyNodePool, keyServiceAccountKey, keyProjectIAMMember, keyProviderConfigHelm, keyProviderConfigK8s} {
		observed[k] = observedNamed("obs-" + k)
	}
	rsp := run(t, xrJSON(baseParams), observed)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}

	used := map[string][2]string{
		keyCluster:           {"container.gcp.m.upbound.io/v1beta1", "Cluster"},
		keyNodePool:          {"container.gcp.m.upbound.io/v1beta1", "NodePool"},
		keyServiceAccount:    {"cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccount"},
		keyServiceAccountKey: {"cloudplatform.gcp.m.upbound.io/v1beta1", "ServiceAccountKey"},
		keyProjectIAMMember:  {"cloudplatform.gcp.m.upbound.io/v1beta1", "ProjectIAMMember"},
	}
	users := map[string][2]string{
		keyProviderConfigHelm: {"helm.m.crossplane.io/v1beta1", "ProviderConfig"},
		keyProviderConfigK8s:  {"kubernetes.m.crossplane.io/v1alpha1", "ProviderConfig"},
	}
	wantNames := []string{keyConnectionSecret, keyCluster, keyNodePool, keyProjectIAMMember, keyProviderConfigHelm, keyProviderConfigK8s, keyServiceAccount, keyServiceAccountKey, keyWorkloadIdentitySetting}
	for u := range used {
		for b := range users {
			n := "usage-" + u + "-by-" + b
			wantNames = append(wantNames, n)

			if diff := cmp.Diff(map[string]any{
				"replayDeletion": true,
				"reason":         u + " must stay until every in-cluster resource using " + b + " is deleted",
				"of": map[string]any{
					"apiVersion":  used[u][0],
					"kind":        used[u][1],
					"resourceRef": map[string]any{"name": "obs-" + u},
				},
				"by": map[string]any{
					"apiVersion":  users[b][0],
					"kind":        users[b][1],
					"resourceRef": map[string]any{"name": "obs-" + b},
				},
			}, at(t, rsp, n, "spec")); diff != "" {
				t.Errorf("%s: spec (-want +got):\n%s", n, diff)
			}
			if got := at(t, rsp, n, "apiVersion"); got != "protection.crossplane.io/v1beta1" {
				t.Errorf("%s: apiVersion: got %v", n, got)
			}
			if got := at(t, rsp, n, "kind"); got != "Usage" {
				t.Errorf("%s: kind: got %v", n, got)
			}
		}
	}
	slices.Sort(wantNames)
	if diff := cmp.Diff(wantNames, names(rsp)); diff != "" {
		t.Errorf("desired resources (-want +got):\n%s", diff)
	}
}

func TestDeletionOrderingWaitsForBothSides(t *testing.T) {
	// The cluster is observed but no ProviderConfig is: there is nothing to order yet.
	rsp := run(t, xrJSON(baseParams), map[string]*fnv1.Resource{
		keyServiceAccount: {Resource: resource.MustStructJSON(observedSA(true))},
		keyCluster:        observedNamed("obs-cluster"),
	})
	for _, n := range names(rsp) {
		if strings.HasPrefix(n, "usage-") {
			t.Errorf("%s: composed before both sides were observed", n)
		}
	}
}
