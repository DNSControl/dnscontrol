package models

import "testing"

func TestValidateZoneGroupName(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"primary", false},
		{"Primary", false},
		{"eu-west_1.x", false},
		{"", true},
		{"a,b", true},
		{"a=b", true},
		{"a*", true},
		{"!a", true},
		{"a!b", true},
		{"a b", true},
		{"a\tb", true},
		{"all", true},
		{"ALL", true},
		{"none", true},
		{"None", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateZoneGroupName(tt.name)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateZoneGroupName(%q) error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}
