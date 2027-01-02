package ionos

import (
	"reflect"
	"testing"
)

func TestListZones(t *testing.T) {
	p, _ := newTestProvider(t)
	got, err := p.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"example.com"}) {
		t.Errorf("zones = %v", got)
	}
}
