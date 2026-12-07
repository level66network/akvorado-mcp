package tools

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// unsetValues lists, by argument, the values that mean the same as leaving it
// out. Models send them, and the schemas only allow real values.
var unsetValues = map[string][]string{
	"dimensions": {`null`},
	"sections":   {`null`},
	"units":      {`""`},
	"rank_by":    {`""`},
	"points":     {`0`},
}

// isUnset tells whether an argument can be dropped. compare_traffic has no
// rank_by, as it ranks by average: asking for that changes nothing.
func isUnset(tool, argument, value string) bool {
	if tool == "compare_traffic" && argument == "rank_by" && value == `"`+defaultRank+`"` {
		return true
	}
	return slices.Contains(unsetValues[argument], value)
}

// dropUnset removes such arguments before they are checked against the schema.
func dropUnset(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		if call, ok := request.(*mcp.CallToolRequest); ok {
			request = withoutUnset(call)
		}
		return next(ctx, method, request)
	}
}

// withoutUnset returns the call as it is, or a copy without the unset
// arguments.
func withoutUnset(call *mcp.CallToolRequest) *mcp.CallToolRequest {
	var arguments map[string]json.RawMessage
	// Anything but an object is left for the schema to refuse.
	if json.Unmarshal(call.Params.Arguments, &arguments) != nil {
		return call
	}
	kept := map[string]json.RawMessage{}
	for name, value := range arguments {
		if !isUnset(call.Params.Name, name, string(value)) {
			kept[name] = value
		}
	}
	// The library cannot fill defaults into null, so it becomes an empty object.
	if arguments != nil && len(kept) == len(arguments) {
		return call
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return call
	}
	params, changed := *call.Params, *call
	params.Arguments, changed.Params = encoded, &params
	return &changed
}
