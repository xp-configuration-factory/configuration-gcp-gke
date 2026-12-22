// Package main generates the composition tests for the GKE composite.
package main

import (
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

const (
	compositionPath = "apis/gke/composition.yaml"
	xrdPath         = "apis/gke/definition.yaml"
	// The shipped example is the XR under test; its path resolves from the project root.
	xrPath = "examples/gke-xr.yaml"
)

func main() {
	tests := []metav1alpha1.CompositionTest{
		compositionTest("test-gke-cluster", expectedResources(), observedResources()),
		compositionTest("deletion-ordering-usages", usageResources(), usageObservedResources()),
	}
	if len(tests) == 0 { // an empty items list is not an error to up: the run just has fewer tests
		fmt.Fprintln(os.Stderr, "no tests generated")
		os.Exit(1)
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func compositionTest(name string, assert, observed []any) metav1alpha1.CompositionTest {
	assertResources := resourcesToItems[metav1alpha1.CompositionTestSpecAssertResourcesItem](assert...)
	observedResources := resourcesToItems[metav1alpha1.CompositionTestSpecObservedResourcesItem](observed...)
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources:   &assertResources,
			CompositionPath:   ptr.To(compositionPath),
			ObservedResources: &observedResources,
			TimeoutSeconds:    ptr.To(60),
			Validate:          ptr.To(false),
			XrPath:            ptr.To(xrPath),
			XrdPath:           ptr.To(xrdPath),
		},
	}
}
