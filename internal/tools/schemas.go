package tools

import (
	"encoding/json"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
)

// The longest prefixes Akvorado accepts to truncate addresses to.
const (
	maxTruncateV4 = 32
	maxTruncateV6 = 128
)

var (
	summableUnits = []string{defaultUnits, "l2bps", "pps", "fps"}
	allUnits      = append(slices.Clone(summableUnits), "inl2%", "outl2%")
	rankings      = []string{defaultRank, "max", "last"}
	completions   = []string{"column", "operator", "value"}
)

// constraint narrows the schema of one argument.
type constraint func(*jsonschema.Schema)

// constraints lists, by argument, what its Go type cannot say.
type constraints map[string][]constraint

var (
	topArguments = constraints{
		"dimensions": {notEmpty}, "units": units(allUnits), "rank_by": rankBy(),
		"limit": rowCount(defaultLimit), "truncate_v4": prefix(maxTruncateV4), "truncate_v6": prefix(maxTruncateV6),
	}
	seriesArguments = constraints{
		"units": units(allUnits), "rank_by": rankBy(), "limit": rowCount(defaultLimit),
		"truncate_v4": prefix(maxTruncateV4), "truncate_v6": prefix(maxTruncateV6),
		"points": {between(minPoints, maxPoints), byDefault(defaultPoints)},
	}
	chartArguments = constraints{
		"units": units(allUnits),
		"limit": {between(0, maxLayers), byDefault(defaultLayers)},
	}
	sankeyArguments = constraints{
		"dimensions": {atLeastItems(2)}, "units": units(summableUnits), "rank_by": rankBy(),
		"limit":       {between(0, maxSankeyPaths), byDefault(defaultLimit)},
		"truncate_v4": prefix(maxTruncateV4), "truncate_v6": prefix(maxTruncateV6),
	}
	compareArguments = constraints{
		"dimensions": {notEmpty}, "units": units(summableUnits), "limit": rowCount(defaultLimit),
		"truncate_v4": prefix(maxTruncateV4), "truncate_v6": prefix(maxTruncateV6),
	}
	spikeArguments  = constraints{"units": units(summableUnits), "limit": rowCount(defaultContributors)}
	reportArguments = constraints{
		"units": units(summableUnits), "limit": rowCount(defaultLimit),
		"truncate_v4": prefix(maxTruncateV4), "truncate_v6": prefix(maxTruncateV6),
		"sections": {itemsOneOf(sectionNames()), byDefault(defaultSections)},
	}
	completeArguments = constraints{"what": {oneOf(completions)}}
)

// inputSchema describes the arguments of a tool: their types as inferred from
// In, narrowed by the constraints. Like mcp.AddTool, it panics on a mistake in
// the program.
func inputSchema[In any](narrow constraints) *jsonschema.Schema {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	for _, property := range schema.Properties {
		// Go slices may be null. Arguments are left out instead.
		if slices.Contains(property.Types, "array") {
			property.Type, property.Types = "array", nil
		}
	}
	for name, all := range narrow {
		for _, apply := range all {
			apply(schema.Properties[name])
		}
	}
	return schema
}

func units(allowed []string) []constraint {
	return []constraint{oneOf(allowed), byDefault(defaultUnits)}
}

func rankBy() []constraint { return []constraint{oneOf(rankings), byDefault(defaultRank)} }

// rowCount allows 0, which stands for the default. The largest number depends on
// the instance or does not exist.
func rowCount(preset int) []constraint {
	return []constraint{atLeast(0), byDefault(preset)}
}

// prefix allows 0, which means no truncation.
func prefix(longest int) []constraint { return []constraint{between(0, longest)} }

func atLeast(low int) constraint {
	return func(s *jsonschema.Schema) { s.Minimum = jsonschema.Ptr(float64(low)) }
}

func between(low, high int) constraint {
	return func(s *jsonschema.Schema) {
		atLeast(low)(s)
		s.Maximum = jsonschema.Ptr(float64(high))
	}
}

func notEmpty(s *jsonschema.Schema) { atLeastItems(1)(s) }

func atLeastItems(count int) constraint {
	return func(s *jsonschema.Schema) { s.MinItems = jsonschema.Ptr(count) }
}

func oneOf(values []string) constraint {
	return func(s *jsonschema.Schema) {
		for _, value := range values {
			s.Enum = append(s.Enum, value)
		}
	}
}

func itemsOneOf(values []string) constraint {
	return func(s *jsonschema.Schema) { oneOf(values)(s.Items) }
}

// byDefault states the default. The library fills it in for an argument that is
// left out.
func byDefault(value any) constraint {
	return func(s *jsonschema.Schema) {
		encoded, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		s.Default = encoded
	}
}
