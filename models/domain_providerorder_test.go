package models

import (
	"encoding/json"
	"slices"
	"testing"
)

func instanceNames(ps []*DNSProviderInstance) []string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.Name
	}
	return names
}

func TestDNSProviderInstancesInOrder(t *testing.T) {
	// DNSProviderInstances is sorted by name, as preloadProviders() leaves it.
	instances := func() []*DNSProviderInstance {
		return []*DNSProviderInstance{
			{Name: "alpha"},
			{Name: "mike"},
			{Name: "zulu"},
		}
	}
	tests := []struct {
		name  string
		order []string
		want  []string
	}{
		{"full order", []string{"zulu", "alpha", "mike"}, []string{"zulu", "alpha", "mike"}},
		{"no order (old IR)", nil, []string{"alpha", "mike", "zulu"}},
		{"partial order", []string{"mike"}, []string{"mike", "alpha", "zulu"}},
		{"unknown names ignored", []string{"nope", "zulu"}, []string{"zulu", "alpha", "mike"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := &DomainConfig{DNSProviderInstances: instances(), DNSProviderOrder: tt.order}
			if got := instanceNames(dc.DNSProviderInstancesInOrder()); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDNSProviderOrderJSON(t *testing.T) {
	// The order survives an IR round trip.
	dc := &DomainConfig{
		Name:             "example.com",
		DNSProviderNames: map[string]int{"alpha": -1, "zulu": -1},
		DNSProviderOrder: []string{"zulu", "alpha"},
	}
	data, err := json.Marshal(dc)
	if err != nil {
		t.Fatal(err)
	}
	var got DomainConfig
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.DNSProviderOrder, dc.DNSProviderOrder) {
		t.Errorf("DNSProviderOrder = %v, want %v", got.DNSProviderOrder, dc.DNSProviderOrder)
	}

	// An empty order is omitted, so domains without SERVICE() are unchanged.
	data, err = json.Marshal(&DomainConfig{Name: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["dnsProviderOrder"]; ok {
		t.Errorf("empty dnsProviderOrder should be omitted: %s", data)
	}
}
