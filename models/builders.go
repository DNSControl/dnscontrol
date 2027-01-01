package models

import "fmt"

// RecordBuilderFn is a function that generates RecordConfigs for a builder type.
// RecordBuilderFn is the Go implementation of a builder: a function in
// dnsconfig.js that generates zero or more records.
//
// subdomain is the D_EXTEND() subdomain the builder was used under, or "" if
// none. It is in IDNA form (punycode, lower case), ready to pass to
// LabelFromDnsconfigjs(). ImportRawRecords() sets .FilePos on every record the
// builder returns, and .SubDomain on those whose type D_EXTEND() relabels, so
// the builder need not.
type RecordBuilderFn func(dc *DomainConfig, ttl uint32, args []any, subdomain string) (Records, error)

var mapBuilderNameToFn = make(map[string]RecordBuilderFn)

// RegisterBuilder registers a fake type that generates one or more RecordConfigs.
func RegisterBuilder(typeName string, genFn RecordBuilderFn) {

	// typenum -> function that runs the generator and returns a list of RecordConfigs.
	if s, exists := mapBuilderNameToFn[typeName]; exists {
		panic(fmt.Sprintf("mapGeneratorNameToFn[%s] already in use by %v", typeName, s))
	}
	mapBuilderNameToFn[typeName] = genFn
}

// IsBuilder reports whether name is a registered builder.
func IsBuilder(name string) bool {
	_, ok := mapBuilderNameToFn[name]
	return ok
}

func (dc *DomainConfig) runBuilder(typeName string, ttl uint32, args []any, subdomain string) (recs Records, err error) {
	// The args come from dnsconfig.js, so they are user input and must not
	// panic dnscontrol.  A value that mustbe.* cannot convert is invalid
	// input.  Any other panic is a bug in the builder; report it as an
	// error (with its stack trace) instead of crashing.
	defer func() {
		if r := recover(); r != nil {
			recs, err = nil, fmt.Errorf("building %s record (args=%v): %w", typeName, args, recoveredError(r))
		}
	}()
	return mapBuilderNameToFn[typeName](dc, ttl, args, subdomain)
}
