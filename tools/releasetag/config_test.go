package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/DiiKhanh/burrow/internal/appconfig"
)

func TestThisProjectsVersionCanBeTagged(t *testing.T) {
	config, err := appconfig.Load(context.Background(), filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if !versionPattern.MatchString(config.Version) {
		t.Errorf("version = %q, want X.Y.Z", config.Version)
	}
}
