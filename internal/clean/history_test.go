package clean_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DiiKhanh/burrow/internal/clean"
	"github.com/DiiKhanh/burrow/internal/removal"
	"github.com/DiiKhanh/burrow/internal/removal/removaltest"
)

type historyLine struct {
	Time  time.Time `json:"time"`
	Items []struct {
		ID      string `json:"id"`
		Path    string `json:"path"`
		Bytes   int64  `json:"bytes"`
		Method  string `json:"method"`
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	} `json:"items"`
}

func TestCleanAppendsOneHistoryLinePerItem(t *testing.T) {
	home := newHome(t)
	cache := writeFile(t, home, "Library/Caches/app.cache", 10)
	logs := writeFile(t, home, "Library/Logs/app.log", 20)
	documents := filepath.Join(home, "Documents")
	engine := scannedEngine(t, home, clean.JunkGroup{ID: clean.AppCaches, RemovalMethod: clean.Delete, Items: []clean.JunkItem{
		{ID: "cache", Path: cache, Bytes: 10},
		{ID: "documents", Path: documents, Bytes: 30},
		{ID: "logs", Path: logs, Bytes: 20},
	}})
	before := time.Now().Add(-time.Second)

	if _, err := engine.Clean(context.Background(), []string{"cache", "documents", "forged"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Clean(context.Background(), []string{"logs"}, nil); err != nil {
		t.Fatal(err)
	}

	lines := readHistory(t, filepath.Join(home, "Library/Application Support/Burrow/history.jsonl"))
	if len(lines) != 4 {
		t.Fatalf("history has %d lines, want 4", len(lines))
	}
	if lines[0].Time.Before(before) || lines[0].Time.After(time.Now()) {
		t.Errorf("first run time = %v, want about now", lines[0].Time)
	}
	type entry struct {
		ID, Path, Method, Outcome, Reason string
		Bytes                             int64
	}
	var first []entry
	for _, line := range lines[:3] {
		if len(line.Items) != 1 || !line.Time.Equal(lines[0].Time) {
			t.Fatalf("history line = %+v, want one item at the time of its run %v", line, lines[0].Time)
		}
		item := line.Items[0]
		first = append(first, entry{item.ID, item.Path, item.Method, item.Outcome, item.Reason, item.Bytes})
	}
	wantFirst := []entry{
		{"forged", "", "", "skipped", "protected", 0},
		{"cache", cache, "delete", "removed", "", 10},
		{"documents", documents, "delete", "skipped", "protected", 30},
	}
	if len(first) != len(wantFirst) {
		t.Fatalf("first run items = %+v, want %+v", first, wantFirst)
	}
	for i := range wantFirst {
		if first[i] != wantFirst[i] {
			t.Errorf("first run item %d = %+v, want %+v", i, first[i], wantFirst[i])
		}
	}
	if len(lines[3].Items) != 1 || lines[3].Items[0].Path != logs || lines[3].Items[0].Outcome != "removed" {
		t.Errorf("second run items = %+v, want %s removed", lines[3].Items, logs)
	}
	if !lines[3].Time.After(lines[0].Time) {
		t.Errorf("second run time = %v, want after %v", lines[3].Time, lines[0].Time)
	}
}

func TestCleanLogsNothingForARunStoppedBeforeItsFirstItem(t *testing.T) {
	home := newHome(t)
	cache := writeFile(t, home, "Library/Caches/app.cache", 10)
	engine := scannedEngine(t, home, clean.JunkGroup{ID: clean.AppCaches, RemovalMethod: clean.Delete, Items: []clean.JunkItem{
		{ID: "cache", Path: cache, Bytes: 10},
	}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := engine.Clean(ctx, []string{"cache"}, nil); err == nil {
		t.Fatal("Clean with a cancelled context succeeded")
	}

	assertGone(t, filepath.Join(home, "Library/Application Support/Burrow/history.jsonl"))
	assertExists(t, cache)
}

// A force quit or a crash ends the run anywhere: what was removed by then must
// be in the history already, before the run goes on.
func TestCleanLogsEachItemBeforeGoingOn(t *testing.T) {
	home := newHome(t)
	cache := writeFile(t, home, "Library/Caches/app.cache", 10)
	logs := writeFile(t, home, "Library/Logs/app.log", 20)
	engine := scannedEngine(t, home, clean.JunkGroup{ID: clean.AppCaches, RemovalMethod: clean.Delete, Items: []clean.JunkItem{
		{ID: "cache", Path: cache, Bytes: 10},
		{ID: "logs", Path: logs, Bytes: 20},
	}})

	_, err := engine.Clean(context.Background(), []string{"cache", "logs"}, func(progress clean.CleanProgress) error {
		if progress.Cleaned == 0 {
			return nil
		}
		if runs := removaltest.History(t, home); len(runs) != progress.Cleaned {
			t.Errorf("history has %d lines after %d items", len(runs), progress.Cleaned)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Quitting stops Runs while an item is being removed: that item is finished
// and logged, and no other one is touched.
func TestCleanStopsAfterTheItemInHandWhenRunsStop(t *testing.T) {
	home := newHome(t)
	first := writeFile(t, home, "Library/Caches/first.cache", 10)
	second := writeFile(t, home, "Library/Caches/second.cache", 20)
	runs := new(removal.Runs)
	var idle <-chan struct{}
	remover := &removaltest.FakeRemover{TrashDir: trashDir(home), Fail: func(string) error {
		idle = runs.Stop()
		select {
		case <-idle:
			t.Error("Runs are idle while an item is being removed")
		default:
		}
		return nil
	}}
	engine := clean.NewEngine(clean.Options{
		Scanner: fixedScan(clean.JunkGroup{ID: clean.AppCaches, RemovalMethod: clean.Delete, Items: []clean.JunkItem{
			{ID: "first", Path: first, Bytes: 10},
			{ID: "second", Path: second, Bytes: 20},
		}}),
		Home: home, Remover: remover, Processes: removaltest.NewFakeProcesses(), Logger: quiet, Runs: runs,
	})
	if _, err := engine.Scan(context.Background(), nil); err != nil {
		t.Fatal(err)
	}

	_, err := engine.Clean(context.Background(), []string{"first", "second"}, nil)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	select {
	case <-idle:
	default:
		t.Error("Runs are not idle once the run ended")
	}
	assertGone(t, first)
	assertExists(t, second)
	logged := removaltest.History(t, home)
	if len(logged) != 1 || logged[0].Items[0].Path != first || logged[0].Items[0].Outcome != removal.Removed {
		t.Errorf("history = %+v, want only %s removed", logged, first)
	}

	if _, err := engine.Clean(context.Background(), []string{"second"}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Clean once Runs stopped: error = %v, want context.Canceled", err)
	}
	assertExists(t, second)
}

func readHistory(t *testing.T, path string) []historyLine {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	var lines []historyLine
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var line historyLine
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatalf("history line %q: %v", scanner.Text(), err)
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestCleanHistoryNamesHowEachItemWasRemoved(t *testing.T) {
	home := newHome(t)
	cache := writeFile(t, home, "Library/Caches/app.cache", 10)
	leftover := writeFile(t, home, "Library/Application Support/Gone App/data", 20)
	engine := scannedEngine(t, home,
		clean.JunkGroup{ID: clean.AppCaches, RemovalMethod: clean.Delete, Items: []clean.JunkItem{{ID: "cache", Path: cache, Bytes: 10}}},
		clean.JunkGroup{ID: clean.AppLeftovers, RemovalMethod: clean.MoveToTrash, Items: []clean.JunkItem{{ID: "leftover", Path: leftover, Bytes: 20}}},
	)

	if _, err := engine.Clean(context.Background(), []string{"cache", "leftover"}, nil); err != nil {
		t.Fatal(err)
	}

	lines := readHistory(t, filepath.Join(home, "Library/Application Support/Burrow/history.jsonl"))
	if len(lines) != 2 {
		t.Fatalf("history = %+v, want the two items of one run", lines)
	}
	for i, want := range []struct{ id, method string }{{"cache", "delete"}, {"leftover", "move-to-trash"}} {
		if got := lines[i].Items[0]; got.ID != want.id || got.Method != want.method || got.Outcome != "removed" {
			t.Errorf("history item %d = %+v, want %s removed with %s", i, got, want.id, want.method)
		}
	}
}
