package appconfig

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig makes a project whose mygo.config.ts is source.
func writeConfig(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mygo.config.ts"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadReadsTheConfig(t *testing.T) {
	tests := []struct {
		name, source string
		want         Config
	}{
		{"object", `const name: string = "Burrow";
export default { name, version: "1.2.3", macos: { minimumSystemVersion: "13.0" } };
`, Config{Version: "1.2.3", MinimumSystemVersion: "13.0"}},
		// It gets the command `mygo build` passes, and what it prints is not the config.
		{"function", `export default async ({ command }: { command: string }) => {
  console.log("configuring", command);
  return { version: command === "build" ? "2.0.0" : "0.0.0" };
};
`, Config{Version: "2.0.0"}},
		{"neither setting", `export default { name: "Burrow" };`, Config{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(context.Background(), writeConfig(t, tt.source))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got != tt.want {
				t.Errorf("Load = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadReportsABrokenConfig(t *testing.T) {
	dir := writeConfig(t, `throw new Error("broken config");`)
	_, err := Load(context.Background(), dir)
	if err == nil || !strings.Contains(err.Error(), "broken config") {
		t.Errorf("Load error = %v, want one naming the config's error", err)
	}
}

func TestLoadReadsThisProject(t *testing.T) {
	got, err := Load(context.Background(), filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Version == "" || got.MinimumSystemVersion == "" {
		t.Errorf("Load = %+v, want a version and a minimum system version", got)
	}
}
