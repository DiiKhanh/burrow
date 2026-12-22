package mole

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DiiKhanh/burrow/internal/space"
)

// fakeAnalyzer installs script as the analyzer of a fake bundle.
func fakeAnalyzer(t *testing.T, script string) Bundle {
	t.Helper()
	dir := t.TempDir()
	fakeBundle(t, dir)
	if err := os.WriteFile(filepath.Join(dir, AnalyzePath), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return Bundle{dir: dir}
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestMeasurerTranslatesTheOverviewOfTheBundledAnalyzer(t *testing.T) {
	golden, err := filepath.Abs("testdata/analyze-overview.json")
	if err != nil {
		t.Fatal(err)
	}
	// The overview takes no path, and Mole finds Home's rows through HOME.
	bundle := fakeAnalyzer(t, `#!/bin/sh
set -eu
test "$#" -eq 1
test "$1" = --json
test "$HOME" = /Users/test
cat '`+golden+`'
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Overview})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{
		{Name: "User Library", Path: "/Users/test/Library", Bytes: 73074991104, IsDir: true, ReadState: space.ReadPartial},
		{Name: "Home", Path: "/Users/test", Bytes: 46363366256, IsDir: true, ReadState: space.ReadPartial},
		{Name: "Docker Data", Path: "/Users/test/Library/Containers/com.docker.docker/Data", Bytes: 21561749504, IsDir: true, Insight: true, ReadState: space.ReadComplete},
		{Name: "Applications", Path: "/Applications", Bytes: 19704082432, IsDir: true, ReadState: space.ReadComplete},
		{Name: "System Library", Path: "/Library", Bytes: 6834159616, IsDir: true, ReadState: space.ReadPartial},
		{Name: "Xcode Simulators", Path: "/Users/test/Library/Developer/CoreSimulator/Devices", Bytes: 3065757696, IsDir: true, Insight: true, ReadState: space.ReadComplete},
		{Name: "Old Downloads (90d+)", Path: "/Users/test/Downloads", Bytes: 3017911401, IsDir: true, Insight: true, ReadState: space.ReadComplete},
		{Name: "Homebrew Cache", Path: "/Users/test/Library/Caches/Homebrew", Bytes: 181170176, IsDir: true, Insight: true, ReadState: space.ReadComplete},
		{Name: "System Logs", Path: "/Users/test/Library/Logs", Bytes: 2109440, IsDir: true, Insight: true, ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
}

func TestMeasurerTranslatesAFolderOfTheBundledAnalyzer(t *testing.T) {
	golden, err := filepath.Abs("testdata/analyze-folder.json")
	if err != nil {
		t.Fatal(err)
	}
	// The folder is one argument, however odd its name.
	bundle := fakeAnalyzer(t, `#!/bin/sh
set -eu
test "$#" -eq 2
test "$1" = --json
test "$2" = '/Users/test/Projects'
test "$HOME" = /Users/test
cat '`+golden+`'
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Folder, Path: "/Users/test/Projects"})
	if err != nil {
		t.Fatal(err)
	}
	// Mole names a symlink "<name> →"; it is a link, not a folder to open,
	// even when it points at one. A folder whose own name ends in " →"
	// keeps it.
	want := []space.MeasuredItem{
		{Name: "app", Path: "/Users/test/Projects/app", Bytes: 3002368, IsDir: true, ReadState: space.ReadComplete},
		{Name: "node_modules", Path: "/Users/test/Projects/node_modules", Bytes: 2400000, IsDir: true, Regenerable: true, ReadState: space.ReadComplete},
		{Name: "Ảnh chụp", Path: "/Users/test/Projects/Ảnh chụp", Bytes: 1500000, IsDir: true, ReadState: space.ReadComplete},
		{Name: "real", Path: "/Users/test/Projects/real", Bytes: 500000, IsDir: true, ReadState: space.ReadComplete},
		{Name: `quote"and'apostrophe.txt`, Path: `/Users/test/Projects/quote"and'apostrophe.txt`, Bytes: 12000, ReadState: space.ReadComplete},
		{Name: "Drafts →", Path: "/Users/test/Projects/Drafts →", Bytes: 9000, IsDir: true, ReadState: space.ReadComplete},
		{Name: "emoji 📦", Path: "/Users/test/Projects/emoji 📦", Bytes: 700, IsDir: true, ReadState: space.ReadComplete},
		{Name: "data link", Path: "/Users/test/Projects/data link", ReadState: space.ReadComplete},
		{Name: "shortcut", Path: "/Users/test/Projects/shortcut", ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
	wantFiles := []space.MeasuredItem{
		{Name: "app.dmg", Path: "/Users/test/Projects/app/build/app.dmg", Bytes: 2900000, ReadState: space.ReadComplete},
		{Name: "IMG 0001.heic", Path: "/Users/test/Projects/Ảnh chụp/IMG 0001.heic", Bytes: 1500000, ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.LargestFiles, wantFiles) {
		t.Errorf("largest files = %#v, want %#v", measurement.LargestFiles, wantFiles)
	}
}

// Mole prints last_access only; the time a row was last modified is Burrow's
// to read, of the link itself for a symlink. A row gone by then has none.
func TestMeasurerAddsWhenEachRowWasLastModified(t *testing.T) {
	folder := t.TempDir()
	old := filepath.Join(folder, "old.zip")
	if err := os.WriteFile(old, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(old, modified, modified); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(folder, "link")
	if err := os.Symlink(old, link); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(folder, "gone")
	bundle := fakeAnalyzer(t, `#!/bin/sh
cat <<'EOF'
{"overview": false, "path": "`+folder+`", "entries": [
  {"name": "old.zip", "path": "`+old+`", "size": 3, "last_access": "2026-10-30T03:33:52Z"},
  {"name": "link →", "path": "`+link+`", "size": 0},
  {"name": "gone", "path": "`+gone+`", "size": 1}
]}
EOF
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())
	before := time.Now().Add(-time.Minute)

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Folder, Path: folder})
	if err != nil {
		t.Fatal(err)
	}
	if len(measurement.Items) != 3 {
		t.Fatalf("items = %#v, want 3", measurement.Items)
	}
	if got := measurement.Items[0].ModTime; !got.Equal(modified) {
		t.Errorf("old.zip modified %v, want %v", got, modified)
	}
	if got := measurement.Items[1].ModTime; got.Before(before) {
		t.Errorf("link modified %v, want the link's own time, not its target's", got)
	}
	if got := measurement.Items[2].ModTime; !got.IsZero() {
		t.Errorf("gone modified %v, want no time", got)
	}
}

// Mole says "unavailable", with no reason, both of a row macOS refused and of
// one it gave up on after its 30 s limit. Burrow tells them apart by listing
// the folder itself. Mode 000 stands in for macOS privacy protection.
func TestMeasurerTellsARefusedFolderFromOneMoleGaveNoSizeFor(t *testing.T) {
	folder := t.TempDir()
	rows := []struct {
		name  string
		isDir bool
		want  space.ReadState
	}{
		{name: "slow", isDir: true, want: space.ReadUnmeasured},
		{name: "empty", isDir: true, want: space.ReadUnmeasured},
		{name: "refused", isDir: true, want: space.ReadUnavailable},
		{name: "gone", isDir: true, want: space.ReadUnavailable},
		{name: "file", isDir: false, want: space.ReadUnavailable},
		{name: "link →", isDir: true, want: space.ReadUnavailable},
	}
	path := func(name string) string { return filepath.Join(folder, strings.TrimSuffix(name, symlinkSuffix)) }
	for _, dir := range []string{"slow/inside", "empty", "refused"} {
		if err := os.MkdirAll(filepath.Join(folder, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path("file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path("slow"), path("link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path("refused"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path("refused"), 0o755); err != nil {
			t.Error(err)
		}
	})
	entries := make([]analyzeEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, analyzeEntry{Name: row.name, Path: path(row.name), ScanStatus: "unavailable", IsDir: row.isDir})
	}
	targets := []space.MeasureTarget{{Kind: space.Overview}, {Kind: space.Folder, Path: folder}}
	for _, target := range targets {
		t.Run(string(target.Kind), func(t *testing.T) {
			output, err := json.Marshal(analyzeOutput{Overview: target.Kind == space.Overview, Path: target.Path, Entries: entries})
			if err != nil {
				t.Fatal(err)
			}
			bundle := fakeAnalyzer(t, "#!/bin/sh\ncat <<'EOF'\n"+string(output)+"\nEOF\n")
			measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

			measurement, err := measurer.Measure(context.Background(), target)
			if err != nil {
				t.Fatal(err)
			}
			if len(measurement.Items) != len(rows) {
				t.Fatalf("items = %#v, want %d", measurement.Items, len(rows))
			}
			for i, row := range rows {
				// The overview carries no mark on a symlink's name.
				if target.Kind == space.Overview && row.name == "link →" {
					continue
				}
				if got := measurement.Items[i].ReadState; got != row.want {
					t.Errorf("%s: read state %q, want %q", row.name, got, row.want)
				}
			}
		})
	}
}

// Mole says of each row how much of it could be read. A folder it could not
// read still lists; large_files carry no state, since Mole read them to find
// them.
func TestMeasurerTranslatesWhatTheBundledAnalyzerCouldNotRead(t *testing.T) {
	golden, err := filepath.Abs("testdata/analyze-folder-unreadable.json")
	if err != nil {
		t.Fatal(err)
	}
	bundle := fakeAnalyzer(t, "#!/bin/sh\ncat '"+golden+"'\n")
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Folder, Path: "/Users/test/Projects"})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{
		{Name: "mixed", Path: "/Users/test/Projects/mixed", Bytes: 2097152, IsDir: true, ReadState: space.ReadPartial},
		{Name: "notes.txt", Path: "/Users/test/Projects/notes.txt", Bytes: 4096, ReadState: space.ReadComplete},
		{Name: "locked", Path: "/Users/test/Projects/locked", IsDir: true, ReadState: space.ReadUnavailable},
	}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
	wantFiles := []space.MeasuredItem{
		{Name: "a.bin", Path: "/Users/test/Projects/mixed/open/a.bin", Bytes: 2097152, ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.LargestFiles, wantFiles) {
		t.Errorf("largest files = %#v, want %#v", measurement.LargestFiles, wantFiles)
	}
}

func TestMeasurerRefusesOutputItCannotTrust(t *testing.T) {
	folder := space.MeasureTarget{Kind: space.Folder, Path: "/Users/test/Projects"}
	tests := []struct {
		name   string
		target space.MeasureTarget
		output string
	}{
		{name: "not JSON", target: space.MeasureTarget{Kind: space.Overview}, output: `Measuring...`},
		{name: "a folder instead of the overview", target: space.MeasureTarget{Kind: space.Overview}, output: `{"overview": false, "path": "/", "entries": []}`},
		{name: "the overview instead of a folder", target: folder, output: `{"overview": true, "path": "/", "entries": []}`},
		{name: "another folder", target: folder, output: `{"overview": false, "path": "/Users/test", "entries": []}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bundle := fakeAnalyzer(t, "#!/bin/sh\ncat <<'EOF'\n"+test.output+"\nEOF\n")
			measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

			_, err := measurer.Measure(context.Background(), test.target)
			if err == nil {
				t.Fatal("Measure trusted the output, want an error")
			}
		})
	}
}

// One row Mole got wrong costs that row, not the whole Measure.
func TestMeasurerLeavesOutItemsItCannotTrust(t *testing.T) {
	bundle := fakeAnalyzer(t, `#!/bin/sh
cat <<'EOF'
{"overview": true, "entries": [
  {"name": "Relative", "path": "Users/test", "size": 1, "is_dir": true},
  {"name": "Climbs", "path": "/Users/test/../other", "size": 1, "is_dir": true},
  {"name": "Negative", "path": "/Users/test/Library", "size": -1, "is_dir": true},
  {"name": "", "path": "/Users/test/Nameless", "size": 1, "is_dir": true},
  {"scan_status": "complete", "name": "Applications", "path": "/Applications", "size": 7, "is_dir": true}
]}
EOF
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Overview})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{{Name: "Applications", Path: "/Applications", Bytes: 7, IsDir: true, ReadState: space.ReadComplete}}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
}

// A folder's rows are what lies directly in it; anything else is a row
// Mole got wrong.
func TestMeasurerLeavesOutFolderItemsOutsideTheFolder(t *testing.T) {
	bundle := fakeAnalyzer(t, `#!/bin/sh
cat <<'EOF'
{"overview": false, "path": "/Users/test/Projects", "entries": [
  {"scan_status": "complete", "name": "app", "path": "/Users/test/Projects/app", "size": 7, "is_dir": true},
  {"scan_status": "complete", "name": "deeper", "path": "/Users/test/Projects/app/deeper", "size": 1, "is_dir": true},
  {"scan_status": "complete", "name": "Projects", "path": "/Users/test/Projects", "size": 1, "is_dir": true},
  {"scan_status": "complete", "name": "elsewhere", "path": "/Users/test/elsewhere", "size": 1, "is_dir": true}
]}
EOF
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Folder, Path: "/Users/test/Projects"})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{{Name: "app", Path: "/Users/test/Projects/app", Bytes: 7, IsDir: true, ReadState: space.ReadComplete}}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
}

// Mole may find a folder's largest files through Spotlight: one that is
// not below the folder, or that Burrow cannot trust, is left out.
func TestMeasurerLeavesOutLargestFilesOutsideTheFolder(t *testing.T) {
	bundle := fakeAnalyzer(t, `#!/bin/sh
cat <<'EOF'
{"overview": false, "path": "/Users/test/Projects", "entries": [], "large_files": [
  {"name": "deep.iso", "path": "/Users/test/Projects/app/deep.iso", "size": 9},
  {"name": "elsewhere.iso", "path": "/Users/test/elsewhere.iso", "size": 8},
  {"name": "sibling.iso", "path": "/Users/test/Projects2/sibling.iso", "size": 8},
  {"name": "Projects", "path": "/Users/test/Projects", "size": 8},
  {"name": "climbs.iso", "path": "/Users/test/Projects/../climbs.iso", "size": 8},
  {"name": "negative.iso", "path": "/Users/test/Projects/negative.iso", "size": -1},
  {"name": "top.iso", "path": "/Users/test/Projects/top.iso", "size": 7}
]}
EOF
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Folder, Path: "/Users/test/Projects"})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{
		{Name: "deep.iso", Path: "/Users/test/Projects/app/deep.iso", Bytes: 9, ReadState: space.ReadComplete},
		{Name: "top.iso", Path: "/Users/test/Projects/top.iso", Bytes: 7, ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.LargestFiles, want) {
		t.Errorf("largest files = %#v, want %#v", measurement.LargestFiles, want)
	}
}

// Mole marks regenerable folders in the overview too, such as an Insight
// named DerivedData. The overview has no largest files.
func TestMeasurerTranslatesRegenerableOverviewRows(t *testing.T) {
	bundle := fakeAnalyzer(t, `#!/bin/sh
cat <<'EOF'
{"overview": true, "path": "/", "entries": [
  {"scan_status": "complete", "name": "Xcode DerivedData", "path": "/Users/test/Library/Developer/Xcode/DerivedData", "size": 5, "is_dir": true, "insight": true, "cleanable": true}
], "large_files": [
  {"name": "big.iso", "path": "/Users/test/big.iso", "size": 9}
]}
EOF
`)
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	measurement, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Overview})
	if err != nil {
		t.Fatal(err)
	}
	want := []space.MeasuredItem{
		{Name: "Xcode DerivedData", Path: "/Users/test/Library/Developer/Xcode/DerivedData", Bytes: 5, IsDir: true, Insight: true, Regenerable: true, ReadState: space.ReadComplete},
	}
	if !slices.Equal(measurement.Items, want) {
		t.Errorf("items = %#v, want %#v", measurement.Items, want)
	}
	if measurement.LargestFiles != nil {
		t.Errorf("largest files = %#v, want none for the overview", measurement.LargestFiles)
	}
}

func TestMeasurerReportsAnAnalyzerThatFails(t *testing.T) {
	bundle := fakeAnalyzer(t, "#!/bin/sh\necho 'failed to scan directory' >&2\nexit 1\n")
	measurer := NewMeasurer(bundle, "/Users/test", quietLogger())

	_, err := measurer.Measure(context.Background(), space.MeasureTarget{Kind: space.Overview})
	if err == nil {
		t.Fatal("Measure succeeded, want the analyzer's failure")
	}
}

func TestMeasurerCancellationStopsTheWholeAnalyzerProcessGroup(t *testing.T) {
	home := t.TempDir()
	bundle := fakeAnalyzer(t, `#!/bin/sh
set -eu
sleep 30 &
child=$!
printf '%s\n' "$child" > "$HOME/child.pid"
wait "$child"
`)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	measurer := NewMeasurer(bundle, home, quietLogger())
	go func() {
		_, err := measurer.Measure(ctx, space.MeasureTarget{Kind: space.Overview})
		done <- err
	}()

	childPID := waitForChildPID(t, filepath.Join(home, "child.pid"))
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Measure error = %v, want context.Canceled", err)
		}
	case <-time.After(500 * time.Millisecond):
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		cleanupErr := <-done
		t.Fatalf("Measure stayed alive after cancellation because an analyzer child survived; cleanup returned %v", cleanupErr)
	}
	if err := waitForExit(childPID); err != nil {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("analyzer child %d still exists after cancellation: %v", childPID, err)
	}
}
