package removal

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// HistoryPath is where every removal run is logged, inside Burrow's
// Application Support folder under Home.
const HistoryPath = "Library/Application Support/Burrow/history.jsonl"

// HistoryRun is one line of the history file: one item of a removal run. Time
// is when the run started, so the lines of one run share it.
type HistoryRun struct {
	Time  time.Time     `json:"time"`
	Items []HistoryItem `json:"items"`
}

// Outcome is what a run did with one item, as the history file says it.
type Outcome string

const (
	Removed Outcome = "removed"
	Skipped Outcome = "skipped"
)

// HistoryItem is one item of a run in the history file. Reason is set only
// for a skipped item.
type HistoryItem struct {
	ID      string        `json:"id"`
	Path    string        `json:"path"`
	Bytes   int64         `json:"bytes"`
	Method  RemovalMethod `json:"method"`
	Outcome Outcome       `json:"outcome"`
	Reason  SkipReason    `json:"reason,omitempty"`
}

// RunLog logs one removal run to the history file, item by item, so that what
// left the disk is logged however the app ends.
type RunLog struct {
	home    string
	started time.Time
	logger  *slog.Logger
	message string
	failed  bool
}

// NewRunLog returns the log of the run that started at started, writing to the
// history file under home. The first item that cannot be written is logged to
// logger with message; the run goes on.
func NewRunLog(home string, started time.Time, logger *slog.Logger, message string) *RunLog {
	return &RunLog{home: home, started: started, logger: logger, message: message}
}

// Add logs item as one JSON line, so a mistaken removal can be traced later.
func (l *RunLog) Add(item HistoryItem) {
	if err := l.append(item); err != nil && !l.failed {
		l.failed = true
		l.logger.Error(l.message, "error", err)
	}
}

func (l *RunLog) append(item HistoryItem) error {
	line, err := json.Marshal(HistoryRun{Time: l.started, Items: []HistoryItem{item}})
	if err != nil {
		return fmt.Errorf("removal: encoding history: %w", err)
	}
	path := filepath.Join(l.home, filepath.FromSlash(HistoryPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("removal: creating the history folder: %w", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("removal: opening history: %w", err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return fmt.Errorf("removal: writing history: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("removal: closing history: %w", err)
	}
	return nil
}
