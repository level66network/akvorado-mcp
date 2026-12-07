package app_test

import (
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/app"
)

func env(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, set := values[key]
		return value, set
	}
}

const longToken = "0123456789abcdef"

// parse reads a configuration that has a URL.
func parse(values map[string]string, args ...string) (app.Config, error) {
	all := map[string]string{"AKVORADO_URL": "http://a"}
	maps.Copy(all, values)
	return app.ParseConfig(args, env(all), io.Discard)
}

func TestParseConfigFromEnvironment(t *testing.T) {
	cfg, err := app.ParseConfig(nil, env(map[string]string{
		"AKVORADO_URL":     "http://akvorado:8080",
		"AKVORADO_HEADERS": "Remote-User: mcp\nAuthorization: Bearer a:b\n",
	}), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "http://akvorado:8080" || cfg.Listen != "" {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.Headers.Get("Remote-User") != "mcp" || cfg.Headers.Get("Authorization") != "Bearer a:b" {
		t.Errorf("headers = %v", cfg.Headers)
	}
}

func TestFlagsOverrideEnvironment(t *testing.T) {
	cfg, err := app.ParseConfig([]string{"-url", "http://b", "-listen", "127.0.0.1:9000"},
		env(map[string]string{"AKVORADO_URL": "http://a", "MCP_LISTEN": ":1"}), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "http://b" || cfg.Listen != "127.0.0.1:9000" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestParseConfigErrors(t *testing.T) {
	base := map[string]string{"AKVORADO_URL": "http://a"}
	cases := []struct {
		name  string
		args  []string
		extra map[string]string
		want  string
	}{
		{"no url", nil, map[string]string{"AKVORADO_URL": ""}, "AKVORADO_URL"},
		{"header without colon", nil, map[string]string{"AKVORADO_HEADERS": "secretvalue"}, "Name: value"},
		{"open listener", []string{"-listen", ":8080"}, nil, "MCP_AUTH_TOKEN"},
		{"open address", []string{"-listen", "0.0.0.0:8080"}, nil, "MCP_AUTH_TOKEN"},
		{"short token", []string{"-listen", ":8080"}, map[string]string{"MCP_AUTH_TOKEN": longToken[1:]}, "16 characters"},
		{"empty token", []string{"-listen", "127.0.0.1:8080"}, map[string]string{"MCP_AUTH_TOKEN": ""}, "16 characters"},
		{"blank token", []string{"-listen", ":8080", "-allow-unauthenticated"}, map[string]string{"MCP_AUTH_TOKEN": " \n"}, "16 characters"},
		{"bad address", []string{"-listen", "8080"}, nil, "listen"},
		{"stray argument", []string{"serve"}, nil, "unexpected"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{}
			for k, v := range base {
				values[k] = v
			}
			for k, v := range tc.extra {
				values[k] = v
			}
			_, err := app.ParseConfig(tc.args, env(values), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secretvalue") {
				t.Errorf("error leaks the header: %v", err)
			}
		})
	}
}

// The token is only used over HTTP.
func TestStdioIgnoresTheToken(t *testing.T) {
	values := map[string]string{"AKVORADO_URL": "http://a", "MCP_AUTH_TOKEN": "x"}
	if _, err := app.ParseConfig(nil, env(values), io.Discard); err != nil {
		t.Error(err)
	}
}

func TestListenersThatNeedNoOptOut(t *testing.T) {
	cases := []struct {
		args  []string
		token string
	}{
		{[]string{"-listen", "localhost:8080"}, ""},
		{[]string{"-listen", "[::1]:8080"}, ""},
		{[]string{"-listen", ":8080"}, longToken},
		{[]string{"-listen", ":8080", "-allow-unauthenticated"}, ""},
	}
	for _, tc := range cases {
		values := map[string]string{"AKVORADO_URL": "http://a"}
		if tc.token != "" {
			values["MCP_AUTH_TOKEN"] = tc.token
		}
		_, err := app.ParseConfig(tc.args, env(values), io.Discard)
		if err != nil {
			t.Errorf("%v: %v", tc.args, err)
		}
	}
}

func TestParseConfigLimits(t *testing.T) {
	cfg, err := parse(map[string]string{"AKVORADO_HIDE_DIMENSIONS": "SrcAddr, DstAddr,", "AKVORADO_MAX_RANGE": "7d"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Limits.Hidden, []string{"SrcAddr", "DstAddr"}) || cfg.Limits.MaxRange != 7*24*time.Hour {
		t.Errorf("limits = %+v", cfg.Limits)
	}
	cfg, err = parse(nil, "-hide-dimensions", "SrcPort", "-max-range", "90m")
	if err != nil || len(cfg.Limits.Hidden) != 1 || cfg.Limits.MaxRange != 90*time.Minute {
		t.Errorf("limits = %+v, %v", cfg.Limits, err)
	}
	if cfg, err = parse(nil); err != nil || cfg.Limits.Hidden != nil || cfg.Limits.MaxRange != 0 {
		t.Errorf("defaults = %+v, %v", cfg.Limits, err)
	}
	if _, err = parse(map[string]string{"AKVORADO_MAX_RANGE": "forever"}); err == nil {
		t.Error("invalid range accepted")
	}
}

func TestTokenIsReadWithoutSurroundingSpace(t *testing.T) {
	cfg, err := parse(map[string]string{"MCP_AUTH_TOKEN": "0123456789abcdef\n"}, "-listen", "127.0.0.1:0")
	if err != nil || cfg.Token != "0123456789abcdef" {
		t.Errorf("token = %q, %v", cfg.Token, err)
	}
}

func TestParseConfigCharts(t *testing.T) {
	cases := []struct {
		env      string
		args     []string
		disabled bool
	}{
		{env: ""},
		{env: "false"},
		{env: "true", disabled: true},
		{env: "1", disabled: true},
		{args: []string{"-disable-charts"}, disabled: true},
		{env: "true", args: []string{"-disable-charts=false"}},
	}
	for _, tc := range cases {
		cfg, err := parse(map[string]string{"AKVORADO_DISABLE_CHARTS": tc.env}, tc.args...)
		if err != nil || cfg.DisableCharts != tc.disabled {
			t.Errorf("env %q args %v: disabled = %v, %v", tc.env, tc.args, cfg.DisableCharts, err)
		}
	}
	if _, err := parse(map[string]string{"AKVORADO_DISABLE_CHARTS": "yes please"}); err == nil {
		t.Error("invalid value accepted")
	}
}
