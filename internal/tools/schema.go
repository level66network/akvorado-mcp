package tools

import (
	"context"
	"time"
)

type noInput struct{}

type schemaOutput struct {
	// Now is the current time in UTC, to resolve words like "yesterday" with.
	Now          time.Time `json:"now"`
	Version      string    `json:"version"`
	Dimensions   []string  `json:"dimensions"`
	Truncatable  []string  `json:"truncatable"`
	Exporters    []string  `json:"exporters"`
	MaximumLimit int       `json:"max_limit"`
	// MaximumRange is the longest range one query may cover, if limited.
	MaximumRange string `json:"max_range,omitempty"`
	// NetworkContext is the operator's own description of the network.
	NetworkContext string `json:"network_context,omitempty"`
}

func (h handlers) describeSchema(ctx context.Context, _ noInput) (schemaOutput, error) {
	configuration, err := h.api.Configuration(ctx)
	if err != nil {
		return schemaOutput{}, err
	}
	exporters, err := h.api.Exporters(ctx)
	if err != nil {
		return schemaOutput{}, err
	}
	out := schemaOutput{
		Now:            h.now().UTC().Truncate(time.Second),
		NetworkContext: h.networkContext,
		Version:        configuration.Version,
		Dimensions:     append([]string{}, configuration.Dimensions...),
		Truncatable:    append([]string{}, configuration.Truncatable...),
		Exporters:      append([]string{}, exporters...),
		MaximumLimit:   configuration.DimensionsLimit,
	}
	if h.maxRange > 0 {
		out.MaximumRange = h.maxRange.String()
	}
	return out, nil
}
