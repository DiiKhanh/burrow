// Command macosbuild runs mygo with macos.minimumSystemVersion of
// mygo.config.ts as the deployment target of everything it compiles. MyGo
// writes that version into Info.plist but compiles for the build machine's
// macOS, which an older Mac refuses to open.
//
//	go run ./tools/macosbuild build [flags]
//	go run ./tools/macosbuild dev
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/DiiKhanh/burrow/internal/appconfig"
)

const timeout = time.Minute

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "macosbuild:", err)
		os.Exit(1)
	}
}

// run replaces this process with mygo, so that signals reach it directly.
// It returns only on failure.
func run(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	config, err := appconfig.Load(ctx, ".")
	if err != nil {
		return err
	}
	if config.MinimumSystemVersion == "" {
		return errors.New("mygo.config.ts sets no macos.minimumSystemVersion")
	}
	cflags, err := goEnv(ctx, "CGO_CFLAGS")
	if err != nil {
		return err
	}
	ldflags, err := goEnv(ctx, "CGO_LDFLAGS")
	if err != nil {
		return err
	}

	mygo := exec.Command("mygo", args...)
	if mygo.Err != nil {
		return fmt.Errorf("finding mygo (run this through `bun run`): %w", mygo.Err)
	}
	mygo.Env = append(os.Environ(), targetEnv(config.MinimumSystemVersion, cflags, ldflags)...)
	// Environ drops the earlier of two settings of a variable.
	return fmt.Errorf("running mygo: %w", syscall.Exec(mygo.Path, mygo.Args, mygo.Environ()))
}

// targetEnv returns the variables that make a build target macOS version,
// keeping the cgo flags already set. The linker reads
// MACOSX_DEPLOYMENT_TARGET, but Go's build cache ignores it and would reuse
// objects compiled for another version: the version is in the cgo flags
// too, which are part of the cache key.
func targetEnv(version, cflags, ldflags string) []string {
	flag := "-mmacosx-version-min=" + version
	return []string{
		"MACOSX_DEPLOYMENT_TARGET=" + version,
		"CGO_CFLAGS=" + strings.TrimSpace(cflags+" "+flag),
		"CGO_LDFLAGS=" + strings.TrimSpace(ldflags+" "+flag),
	}
}

// goEnv returns what go would use for name, its default included.
func goEnv(ctx context.Context, name string) (string, error) {
	out, err := exec.CommandContext(ctx, "go", "env", name).Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", name, err)
	}
	return strings.TrimSpace(string(out)), nil
}
