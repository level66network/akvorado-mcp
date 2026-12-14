// Package app configures and runs the server.
package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/level66network/akvorado-mcp/internal/guard"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

// minTokenLength keeps guessable tokens out.
const minTokenLength = 16

// Config is the runtime configuration. Secrets only come from the environment so
// that they do not show up in process listings.
type Config struct {
	URL     string
	Headers http.Header
	// Listen is the address of the HTTP transport. Empty selects stdio.
	Listen string
	Token  string
	// NetworkContext is the content of the context file.
	NetworkContext string
	Limits         guard.Limits
	DisableCharts  bool
}

// ParseConfig reads flags and environment variables. Usage and flag errors are
// written to output.
func ParseConfig(args []string, lookup func(string) (string, bool), output io.Writer) (Config, error) {
	getenv := func(name string) string {
		value, _ := lookup(name)
		return value
	}
	options, err := parseFlags(args, getenv, output)
	if err != nil {
		return Config{}, err
	}
	if options.url == "" {
		return Config{}, errors.New("set AKVORADO_URL or -url")
	}
	headers, err := parseHeaders(getenv("AKVORADO_HEADERS"))
	if err != nil {
		return Config{}, err
	}
	networkContext, err := readContext(options.contextFile)
	if err != nil {
		return Config{}, err
	}
	limits, err := parseLimits(options.hidden, options.maxRange)
	if err != nil {
		return Config{}, err
	}
	if options.listen != "" {
		if err := checkListener(options.listen, lookup, options.unauthenticated); err != nil {
			return Config{}, err
		}
	}
	return Config{
		URL: options.url, Headers: headers, Listen: options.listen, Token: strings.TrimSpace(getenv("MCP_AUTH_TOKEN")),
		NetworkContext: networkContext, Limits: limits, DisableCharts: options.disableCharts,
	}, nil
}

// flagValues are the settings that have a flag.
type flagValues struct {
	url, listen, contextFile, hidden, maxRange string
	disableCharts, unauthenticated             bool
}

// parseFlags reads the flags, with the environment as their defaults.
func parseFlags(args []string, getenv func(string) string, output io.Writer) (flagValues, error) {
	chartsOff, err := parseSwitch("AKVORADO_DISABLE_CHARTS", getenv)
	if err != nil {
		return flagValues{}, err
	}
	var values flagValues
	flags := flag.NewFlagSet("akvorado-mcp", flag.ContinueOnError)
	flags.SetOutput(output)
	text := func(target *string, name, variable, usage string) {
		flags.StringVar(target, name, getenv(variable), usage+" ("+variable+")")
	}
	text(&values.url, "url", "AKVORADO_URL", "Akvorado console URL")
	text(&values.listen, "listen", "MCP_LISTEN", "serve streamable HTTP on this address instead of stdio")
	text(&values.contextFile, "context-file", "AKVORADO_CONTEXT_FILE", "text file describing your network to the assistant")
	text(&values.hidden, "hide-dimensions", "AKVORADO_HIDE_DIMENSIONS", "comma-separated dimensions that cannot be queried")
	text(&values.maxRange, "max-range", "AKVORADO_MAX_RANGE", "longest time range of one query, like 12h or 30d")
	flags.BoolVar(&values.disableCharts, "disable-charts", chartsOff, "leave out traffic_chart and traffic_sankey, for models that cannot take images (AKVORADO_DISABLE_CHARTS)")
	flags.BoolVar(&values.unauthenticated, "allow-unauthenticated", false, "listen on a non-loopback address without MCP_AUTH_TOKEN")
	if err := flags.Parse(args); err != nil {
		return flagValues{}, err
	}
	if flags.NArg() > 0 {
		return flagValues{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return values, nil
}

// parseHeaders reads one "Name: value" header per line.
func parseHeaders(value string) (http.Header, error) {
	headers := http.Header{}
	for number, line := range strings.Split(value, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, content, found := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !found || name == "" {
			// The line is not quoted: it may hold a credential.
			return nil, fmt.Errorf("AKVORADO_HEADERS line %d: want \"Name: value\"", number+1)
		}
		headers.Add(name, strings.TrimSpace(content))
	}
	return headers, nil
}

// parseSwitch reads a boolean environment variable, false when unset.
func parseSwitch(name string, getenv func(string) string) (bool, error) {
	value := getenv(name)
	if value == "" {
		return false, nil
	}
	on, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: want true or false, not %q", name, value)
	}
	return on, nil
}

func parseLimits(hidden, maxRange string) (guard.Limits, error) {
	var limits guard.Limits
	for _, name := range strings.Split(hidden, ",") {
		if name = strings.TrimSpace(name); name != "" {
			limits.Hidden = append(limits.Hidden, name)
		}
	}
	if maxRange == "" {
		return limits, nil
	}
	length, err := tools.ParseLength(maxRange)
	if err != nil {
		return limits, fmt.Errorf("maximum range: %w", err)
	}
	limits.MaxRange = length
	return limits, nil
}

// checkListener refuses an HTTP listener that would be open to others without a
// usable token.
func checkListener(address string, lookup func(string) (string, bool), unauthenticated bool) error {
	loopback, err := isLoopback(address)
	if err != nil {
		return err
	}
	token, set := lookup("MCP_AUTH_TOKEN")
	if set && len(strings.TrimSpace(token)) < minTokenLength {
		return fmt.Errorf("MCP_AUTH_TOKEN needs at least %d characters: set a longer one or unset it", minTokenLength)
	}
	if !loopback && !set && !unauthenticated {
		return errors.New("set MCP_AUTH_TOKEN to listen on a non-loopback address, or pass -allow-unauthenticated")
	}
	return nil
}

func isLoopback(address string) (bool, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false, fmt.Errorf("invalid listen address: %w", err)
	}
	if host == "localhost" {
		return true, nil
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback(), nil
}
