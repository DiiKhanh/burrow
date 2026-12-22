package main

import (
	"github.com/DiiKhanh/burrow/internal/removal"
	"github.com/egoist/mygo"
)

// finishRemovalsBeforeQuit holds a quit while a Clean or a Move to Trash
// runs: each stops after the item it is on, and the app quits once that item
// is in the history. It covers closing the last window, ⌘Q, Dock > Quit and
// SIGTERM, not a force quit or the end of the user's session.
//
// The quit is prevented rather than waited for here, because Move to Trash
// needs the main thread: blocking it would deadlock, and once the event loop
// has stopped MyGo drops the call, which then reports no error.
func finishRemovalsBeforeQuit(removals *removal.Runs) {
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		idle := removals.Stop()
		select {
		case <-idle:
		default:
			event.PreventDefault()
			go func() {
				<-idle
				mygo.App.Quit()
			}()
		}
	})
}
