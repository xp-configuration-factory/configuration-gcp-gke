package main

import (
	"encoding/json"
	"fmt"

	"k8s.io/utils/ptr"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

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

// metadata builds the ObjectMeta of an expectation or an observed resource; empty values are left out.
func metadata(name, namespace string, labels, annotations map[string]string) *metav1.ObjectMeta {
	m := &metav1.ObjectMeta{}
	if name != "" {
		m.Name = ptr.To(name)
	}
	if namespace != "" {
		m.Namespace = ptr.To(namespace)
	}
	if labels != nil {
		m.Labels = &labels
	}
	if annotations != nil {
		m.Annotations = &annotations
	}
	return m
}

// composedBy labels a resource as composed by the XR.
func composedBy(xr string) map[string]string {
	return map[string]string{"crossplane.io/composite": xr}
}
