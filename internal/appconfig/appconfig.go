// Package appconfig reads what the repository's tools and tests need from
// mygo.config.ts. The app itself does not use it: MyGo links its settings in.
package appconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// Config is the part of mygo.config.ts read here. A field the file leaves
// out is empty.
type Config struct {
	Version string `json:"version"`
	// MinimumSystemVersion is macos.minimumSystemVersion, the oldest macOS
	// the app opens on.
	MinimumSystemVersion string `json:"minimumSystemVersion"`
}

// loader prints the Config of mygo.config.ts in the working directory as
// JSON, on its last line: whatever the configuration itself prints comes
// before. A configuration exporting a function gets the build command, as
// `mygo build` calls it.
const loader = `
import { pathToFileURL } from "node:url";

const mod = await import(pathToFileURL("mygo.config.ts").href);
let config = await mod.default;
if (typeof config === "function") config = await config({ command: "build" });
console.log(JSON.stringify({
  version: config?.version,
  minimumSystemVersion: config?.macos?.minimumSystemVersion,
}));
`

// Load returns the settings of dir/mygo.config.ts, evaluated by Bun.
func Load(ctx context.Context, dir string) (Config, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "bun", "--eval", loader)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Config{}, fmt.Errorf("appconfig: evaluating mygo.config.ts: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	var config Config
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &config); err != nil {
		return Config{}, fmt.Errorf("appconfig: reading mygo.config.ts: %w", err)
	}
	return config, nil
}
