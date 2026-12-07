package app_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/level66network/akvorado-mcp/internal/app"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "network.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNetworkContextFile(t *testing.T) {
	path := write(t, "\nOur ASN is 64500.\n")
	for name, tc := range map[string]struct {
		args []string
		env  map[string]string
	}{
		"environment": {nil, map[string]string{"AKVORADO_URL": "http://a", "AKVORADO_CONTEXT_FILE": path}},
		"flag":        {[]string{"-context-file", path}, map[string]string{"AKVORADO_URL": "http://a"}},
	} {
		cfg, err := app.ParseConfig(tc.args, env(tc.env), io.Discard)
		if err != nil || cfg.NetworkContext != "Our ASN is 64500." {
			t.Errorf("%s: context = %q, %v", name, cfg.NetworkContext, err)
		}
	}
}

func TestNetworkContextFileErrors(t *testing.T) {
	for want, path := range map[string]string{
		"context file": filepath.Join(t.TempDir(), "absent"),
		"larger than":  write(t, strings.Repeat("a", 17<<10)),
		"UTF-8":        write(t, "\xff\xfe"),
	} {
		_, err := app.ParseConfig([]string{"-context-file", path}, env(map[string]string{"AKVORADO_URL": "http://a"}), io.Discard)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}
