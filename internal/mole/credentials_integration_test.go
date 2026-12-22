//go:build integration

package mole

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Burrow removes what the Scan lists (ADR 0001), so the bundled Mole must
// not list the caches that hold sign-ins, keystores or shell completions,
// nor a folder above them. The files are samples, not real credentials.
func TestIntegrationBundledMoKeepsCredentialCaches(t *testing.T) {
	kept := []string{
		".aws/cli/cache/sample.json",
		".kube/cache/oidc-login/sample",
		".kube/cache/gke_gcloud_auth_plugin_cache",
		".sonar/ssl/truststore.p12",
		".sonar/keystore.p12",
		".oh-my-zsh/cache/completions/_sample",
	}
	// Each sits beside kept files and is a cache Mole does clean: without
	// these, a Scan that skipped the tool altogether would pass.
	listed := []string{
		".kube/cache/discovery",
		".kube/cache/http",
		".sonar/cache/plugin.jar",
		".oh-my-zsh/cache/sample-update",
	}
	home := t.TempDir()
	for _, name := range append([]string{
		".kube/cache/discovery/sample.json",
		".kube/cache/http/sample",
		".sonar/cache/plugin.jar",
		".oh-my-zsh/cache/sample-update",
	}, kept...) {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("sample"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	adapter := NewScanner(bundled(t), home, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	result, err := adapter.Scan(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	covered := make(map[string]bool)
	for _, group := range result.Groups {
		for _, item := range group.Items {
			for _, name := range listed {
				if within(item.Path, filepath.Join(home, filepath.FromSlash(name))) {
					covered[name] = true
				}
			}
			for _, name := range kept {
				if within(item.Path, filepath.Join(home, filepath.FromSlash(name))) {
					t.Errorf("Scan lists %s, which removes %s", item.Path, name)
				}
			}
		}
	}
	for _, name := range listed {
		if !covered[name] {
			t.Errorf("Scan does not list %s, so it did not reach the files kept beside it", name)
		}
	}
}
