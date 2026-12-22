package space

import (
	"context"
	"slices"
	"testing"
)

func TestMeasureSaysWhyAnItemCannotBePicked(t *testing.T) {
	tests := []struct {
		name string
		path string
		want *BlockReason
	}{
		{name: "deep in Home", path: home + "/Projects/app", want: nil},
		{name: "inside a personal folder", path: home + "/Downloads/Xcode.xip", want: nil},
		{name: "Docker's data", path: home + "/Library/Containers/com.docker.docker/Data", want: nil},
		{name: "Home itself", path: home, want: ptr(BlockedTopLevel)},
		{name: "a personal folder", path: home + "/Downloads", want: ptr(BlockedTopLevel)},
		{name: "a hidden folder in Home", path: home + "/.cache", want: ptr(BlockedTopLevel)},
		{name: "a file in Home", path: home + "/notes.txt", want: ptr(BlockedTopLevel)},
		{name: "the User Library", path: home + "/Library", want: ptr(BlockedTopLevel)},
		{name: "outside Home", path: "/Applications", want: ptr(BlockedOutsideHome)},
		{name: "the system Library", path: "/Library/Caches", want: ptr(BlockedOutsideHome)},
		{name: "another home that starts like it", path: home + "-other/Projects", want: ptr(BlockedOutsideHome)},
		{name: "Clean's folder", path: home + "/Library/Logs", want: ptr(BlockedCleanHandles)},
		{name: "inside Clean's folder", path: home + "/Library/Caches/Homebrew", want: ptr(BlockedCleanHandles)},
		{name: "the Trash, in Home but Clean's", path: home + "/.Trash", want: ptr(BlockedCleanHandles)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item := MeasuredItem{Name: "item", Path: test.path, IsDir: true}
			engine := NewEngine(Options{Measurer: &fakeMeasurer{measurement: Measurement{Items: []MeasuredItem{item}}}, Home: home})

			result, err := engine.Measure(context.Background(), MeasureTarget{Kind: Overview})
			if err != nil {
				t.Fatal(err)
			}
			got := result.Items[0].Blocked
			if (got == nil) != (test.want == nil) || got != nil && *got != *test.want {
				t.Errorf("blocked = %v, want %v", deref(got), deref(test.want))
			}
		})
	}
}

func TestMeasureBlocksWhatTheGuardAlwaysRefuses(t *testing.T) {
	pickable := (*BlockReason)(nil)
	tests := []struct {
		name string
		rel  string
		want *BlockReason
	}{
		{name: "iCloud Drive", rel: "Library/Mobile Documents", want: ptr(BlockedProtected)},
		{name: "cloud storage", rel: "Library/CloudStorage", want: ptr(BlockedProtected)},
		{name: "keychains", rel: "Library/Keychains", want: ptr(BlockedProtected)},
		{name: "mail", rel: "Library/Mail", want: ptr(BlockedProtected)},
		{name: "messages", rel: "Library/Messages", want: ptr(BlockedProtected)},
		{name: "Burrow's data", rel: "Library/Application Support/Burrow", want: ptr(BlockedProtected)},
		{name: "Mole's settings", rel: ".config/mole", want: ptr(BlockedProtected)},
		{name: "inside SSH keys", rel: ".ssh/sample_key", want: ptr(BlockedProtected)},
		{name: "inside GnuPG keys", rel: ".gnupg/sample", want: ptr(BlockedProtected)},
		{name: "inside mail", rel: "Library/Mail/V10/sample.mbox", want: ptr(BlockedProtected)},
		{name: "inside mail, in another case", rel: "library/MAIL/V10", want: ptr(BlockedProtected)},
		{name: "a folder holding Burrow's data", rel: "Library/Application Support", want: ptr(BlockedProtected)},
		{name: "another app beside Burrow", rel: "Library/Application Support/Sample Editor", want: pickable},
		{name: "a name that starts like Burrow", rel: "Library/Application Support/Burrow Helper", want: pickable},
		{name: "a name that starts like Mail", rel: "Library/Mail Downloads", want: pickable},
		{name: "other settings beside Mole's", rel: ".config/sample-tool", want: pickable},
		{name: "a first-level folder holding one", rel: ".config", want: ptr(BlockedTopLevel)},
		{name: "a first-level protected folder", rel: ".ssh", want: ptr(BlockedTopLevel)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item := MeasuredItem{Name: "item", Path: home + "/" + test.rel, IsDir: true}
			engine := NewEngine(Options{Measurer: &fakeMeasurer{measurement: Measurement{Items: []MeasuredItem{item}}}, Home: home})

			result, err := engine.Measure(context.Background(), MeasureTarget{Kind: Overview})
			if err != nil {
				t.Fatal(err)
			}
			if got := result.Items[0].Blocked; deref(got) != deref(test.want) {
				t.Errorf("blocked = %v, want %v", deref(got), deref(test.want))
			}
		})
	}
}

// A large file sits anywhere below its folder, so it may be pickable in a
// folder that is not.
func TestMeasureSaysWhyALargestFileCannotBePicked(t *testing.T) {
	measurement := Measurement{LargestFiles: []MeasuredItem{
		{Name: "blob", Path: home + "/Library/Caches/com.example/blob", Bytes: 9},
		{Name: "movie.mov", Path: home + "/Library/Movies/movie.mov", Bytes: 8},
	}}
	engine := NewEngine(Options{Measurer: &fakeMeasurer{measurement: measurement}, Home: home})

	result, err := engine.Measure(context.Background(), MeasureTarget{Kind: Folder, Path: home + "/Library"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"blob", "movie.mov"}; !slices.Equal(names(result.LargestFiles), want) {
		t.Fatalf("largest files = %v, want %v", names(result.LargestFiles), want)
	}
	if got := result.LargestFiles[0].Blocked; got == nil || *got != BlockedCleanHandles {
		t.Errorf("blob blocked = %v, want clean-handles", deref(got))
	}
	if got := result.LargestFiles[1].Blocked; got != nil {
		t.Errorf("movie.mov blocked = %v, want it pickable", *got)
	}
}

// The UI reads blocked as a reason or null, never a missing field.
func TestMeasureSendsAPickableItemsBlockedAsNull(t *testing.T) {
	measurement := Measurement{Items: []MeasuredItem{{Name: "app", Path: home + "/Projects/app", IsDir: true}}}
	engine := NewEngine(Options{Measurer: &fakeMeasurer{measurement: measurement}, Home: home})

	result, err := engine.Measure(context.Background(), MeasureTarget{Kind: Folder, Path: home + "/Projects"})
	if err != nil {
		t.Fatal(err)
	}
	if got := jsonField(t, result.Items[0], "blocked"); got != "null" {
		t.Errorf("blocked = %s, want null", got)
	}
}

func deref(reason *BlockReason) string {
	if reason == nil {
		return "pickable"
	}
	return string(*reason)
}
