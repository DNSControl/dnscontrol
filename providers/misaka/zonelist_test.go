package misaka

import "testing"

func TestListZones(t *testing.T) {
	server := zonesServer(new([]string))
	defer server.Close()

	zones, err := testProvider(server.URL).ListZones()
	if err != nil {
		t.Fatalf("ListZones() error = %v", err)
	}
	if len(zones) != 1 || zones[0] != "example.com" {
		t.Errorf("ListZones() = %v, want [example.com]", zones)
	}
}
