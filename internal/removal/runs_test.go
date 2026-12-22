package removal_test

import (
	"context"
	"testing"

	"github.com/DiiKhanh/burrow/internal/removal"
)

func TestRunsStopWithNothingRunningIsIdle(t *testing.T) {
	runs := new(removal.Runs)
	_, done := runs.Begin(context.Background())
	done()

	select {
	case <-runs.Stop():
	default:
		t.Error("Runs with no run in flight are not idle")
	}
}

func TestRunsStopWaitsForEveryRunInFlight(t *testing.T) {
	runs := new(removal.Runs)
	first, doneFirst := runs.Begin(context.Background())
	second, doneSecond := runs.Begin(context.Background())

	idle := runs.Stop()

	if first.Err() == nil || second.Err() == nil {
		t.Errorf("after Stop the runs' errors are %v and %v, want both canceled", first.Err(), second.Err())
	}
	doneFirst()
	select {
	case <-idle:
		t.Fatal("Runs are idle with a run in flight")
	default:
	}
	doneSecond()
	select {
	case <-runs.Stop():
	default:
		t.Error("Runs are not idle once every run ended")
	}
	<-idle
}

func TestRunsBegunAfterStopAreCanceled(t *testing.T) {
	runs := new(removal.Runs)
	idle := runs.Stop()

	ctx, done := runs.Begin(context.Background())
	done()

	if ctx.Err() == nil {
		t.Error("a run begun after Stop may remove items")
	}
	<-idle
}
