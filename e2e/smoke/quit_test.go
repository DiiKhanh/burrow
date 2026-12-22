//go:build smoke

package smoke

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// quitFiles are moved to Trash in this order, by path, each one slowly.
var quitFiles = []spaceFile{
	{"Projects/first.bin", 1 << 20},
	{"Projects/second.bin", 1 << 20},
	{"Projects/third.bin", 1 << 20},
}

const (
	// slowTrash is how long the test build waits before each move: time to
	// quit while one item is in hand.
	slowTrash = 3 * time.Second
	// intoNextMove is how long after one item left the test quits: the next
	// one is in hand by then, well before it moves.
	intoNextMove = slowTrash / 6
)

// closeWindowScript closes the window as its close button does, after the
// script has returned.
const closeWindowScript = `
setTimeout(() => window.mygo.window.close(), 0);
return true;`

func TestQuittingDuringMoveToTrashFinishesTheItemInHandAndLogsIt(t *testing.T) {
	requireTestBuild(t)
	cases := []struct {
		name string
		quit func(app *page)
	}{
		{"closing the window", func(app *page) {
			var ok bool
			app.eval(&ok, closeWindowScript)
		}},
		{"Quit, as ⌘Q", quitApplication},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := generatedHome(t).Home
			writeSpaceFiles(t, home, quitFiles)
			var paths, names []string
			for _, file := range quitFiles {
				path := filepath.Join(home, filepath.FromSlash(file.path))
				paths = append(paths, path)
				names = append(names, filepath.Base(path))
			}
			before := snapshot(t, home)
			app := startDrivenApp(t, testBuild, home, "BURROW_SMOKE_TRASH_DELAY="+slowTrash.String())
			moveProjectsToTrash(app, names)

			waitUntilGone(t, paths[0], trashTimeout)
			time.Sleep(intoNextMove)
			tc.quit(app)
			select {
			case <-app.app.exited:
			case <-time.After(slowTrash + quitGrace):
				t.Fatalf("the app kept running %s after it was asked to quit", slowTrash+quitGrace)
			}

			if app.app.err != nil {
				t.Errorf("the app exited with %v", app.app.err)
			}
			// The item in hand is finished, and no other one is touched.
			moved := paths[:2]
			for _, path := range moved {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("%s is still in place (lstat error %v)", path, err)
				}
				trashed := filepath.Join(home, ".Trash", filepath.Base(path))
				if _, err := os.Lstat(trashed); err != nil {
					t.Errorf("%s did not reach the fake Trash: %v", path, err)
				}
			}
			assertOnlyRemoved(t, before, moved...)
			assertTrashHistory(t, home, moved)
		})
	}
}

// quitApplication sends the app the quit Apple Event, which MyGo answers with
// the same handler as ⌘Q.
func quitApplication(app *page) {
	app.t.Helper()
	script := fmt.Sprintf(`ObjC.import("AppKit"); $.NSRunningApplication.runningApplicationWithProcessIdentifier(%d).terminate`, app.app.cmd.Process.Pid)
	out, err := exec.Command("osascript", "-l", "JavaScript", "-e", script).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		app.t.Fatalf("asking the app to quit: %v: %s", err, out)
	}
}

// waitUntilGone waits until nothing is at path, and fails after timeout.
func waitUntilGone(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not leave within %s", path, timeout)
		}
		time.Sleep(pollInterval / 5)
	}
}
