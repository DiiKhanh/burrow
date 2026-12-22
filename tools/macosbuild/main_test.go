package main

import (
	"slices"
	"testing"
)

func TestTargetEnvKeepsTheFlagsAlreadySet(t *testing.T) {
	got := targetEnv("13.0", "-O2 -g", "")
	want := []string{
		"MACOSX_DEPLOYMENT_TARGET=13.0",
		"CGO_CFLAGS=-O2 -g -mmacosx-version-min=13.0",
		"CGO_LDFLAGS=-mmacosx-version-min=13.0",
	}
	if !slices.Equal(got, want) {
		t.Errorf("targetEnv = %q, want %q", got, want)
	}
}
