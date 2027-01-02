package models

import (
	"fmt"
	"strings"
	"unicode"
)

// ValidateZoneGroupName returns an error if name can not be used as a
// zone group (see SET_ZONE_GROUPS()). Group names are used in filter
// lists on the command line, such as "--zones GROUP=primary", so they
// must not contain the characters those lists use and must not be one
// of the words the lists reserve.
//
// Keep in sync with _zoneGroupNameError in pkg/js/helpers.js.
func ValidateZoneGroupName(name string) error {
	if name == "" {
		return fmt.Errorf("group name must not be empty")
	}
	if strings.ContainsAny(name, ",=*!") || strings.ContainsFunc(name, unicode.IsSpace) {
		return fmt.Errorf("group name %q must not contain a comma, '=', '*', '!' or whitespace", name)
	}
	if strings.EqualFold(name, "all") || strings.EqualFold(name, "none") {
		return fmt.Errorf("group name %q is reserved", name)
	}
	return nil
}
