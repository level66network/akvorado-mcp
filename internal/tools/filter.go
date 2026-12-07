package tools

import (
	"context"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

type validateInput struct {
	Filter string `json:"filter" jsonschema:"filter expression to check"`
}

type validateOutput struct {
	Valid  bool   `json:"valid"`
	Error  string `json:"error,omitempty"`
	Parsed string `json:"parsed,omitempty"`
}

func (h handlers) validateFilter(ctx context.Context, in validateInput) (validateOutput, error) {
	result, err := h.api.ValidateFilter(ctx, in.Filter)
	if err != nil {
		return validateOutput{}, err
	}
	if result.Message != "ok" {
		return validateOutput{Error: result.Message}, nil
	}
	return validateOutput{Valid: true, Parsed: result.Parsed}, nil
}

type completeInput struct {
	What     string `json:"what" jsonschema:"column, operator or value"`
	Column   string `json:"column,omitempty" jsonschema:"column to complete an operator or value for"`
	Operator string `json:"operator,omitempty" jsonschema:"operator preceding the value"`
	Prefix   string `json:"prefix,omitempty" jsonschema:"text to search for, like part of an AS name"`
}

type completeOutput struct {
	Completions []akvorado.Completion `json:"completions"`
}

func (h handlers) completeFilter(ctx context.Context, in completeInput) (completeOutput, error) {
	completions, err := h.api.CompleteFilter(ctx, akvorado.CompleteQuery{
		What:     in.What,
		Column:   in.Column,
		Operator: in.Operator,
		Prefix:   in.Prefix,
	})
	if err != nil {
		return completeOutput{}, err
	}
	return completeOutput{Completions: append([]akvorado.Completion{}, completions...)}, nil
}
