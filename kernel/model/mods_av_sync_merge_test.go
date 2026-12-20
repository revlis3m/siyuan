package model

import (
	"slices"
	"testing"

	"github.com/siyuan-note/siyuan/kernel/av"
)

// A tiny database: a primary key "name" and a text field "note"; rows are item IDs with a note and its edit time.
type testRow struct {
	id   string
	note string
	at   int64
}

func testAV(rows ...testRow) *av.AttributeView {
	name := &av.KeyValues{Key: &av.Key{ID: "k-name", Name: "Name", Type: av.KeyTypeBlock}}
	note := &av.KeyValues{Key: &av.Key{ID: "k-note", Name: "Note", Type: av.KeyTypeText}}
	view := &av.View{ID: "v1"}
	for _, r := range rows {
		name.Values = append(name.Values, &av.Value{ID: "n-" + r.id, KeyID: "k-name", BlockID: r.id, Type: av.KeyTypeBlock, IsDetached: true, CreatedAt: 1, UpdatedAt: 1, Block: &av.ValueBlock{ID: r.id, Content: r.id}})
		note.Values = append(note.Values, &av.Value{ID: "t-" + r.id, KeyID: "k-note", BlockID: r.id, Type: av.KeyTypeText, CreatedAt: 1, UpdatedAt: r.at, Text: &av.ValueText{Content: r.note}})
		view.ItemIDs = append(view.ItemIDs, r.id)
	}
	return &av.AttributeView{ID: "20260101000000-abcdefg", KeyValues: []*av.KeyValues{name, note}, Views: []*av.View{view}}
}

func testItems(a *av.AttributeView) []string {
	var ids []string
	for _, v := range a.KeyValues[0].Values {
		ids = append(ids, v.BlockID)
	}
	slices.Sort(ids)
	return ids
}

func testNote(a *av.AttributeView, item string) string {
	for _, kv := range a.KeyValues {
		if "k-note" != kv.Key.ID {
			continue
		}
		for _, v := range kv.Values {
			if item == v.BlockID {
				return v.Text.Content
			}
		}
	}
	return "<none>"
}

func TestModsAttributeViewSyncMergeKeepsRowsAddedOnBothDevices(t *testing.T) {
	base := testAV(testRow{"r1", "a", 1})
	winner := testAV(testRow{"r1", "a", 1}, testRow{"w2", "laptop", 5})
	loser := testAV(testRow{"r1", "a", 1}, testRow{"l3", "work pc", 6})
	stats := mergeAttributeViews(base, winner, loser)
	if got := testItems(winner); !slices.Equal(got, []string{"l3", "r1", "w2"}) {
		t.Fatalf("items = %v", got)
	}
	if "work pc" != testNote(winner, "l3") || 1 != stats.RowsAdded || 0 != stats.RowsRemoved {
		t.Fatalf("note %q stats %+v", testNote(winner, "l3"), stats)
	}
	// Placed after the row it followed on the other device.
	if got := winner.Views[0].ItemIDs; !slices.Equal(got, []string{"r1", "l3", "w2"}) {
		t.Fatalf("view order = %v", got)
	}
}

func TestModsAttributeViewSyncMergeKeepsDeletions(t *testing.T) {
	// Deleted on the losing device.
	base := testAV(testRow{"r1", "a", 1}, testRow{"r2", "b", 1})
	winner := testAV(testRow{"r1", "a", 1}, testRow{"r2", "b", 1})
	loser := testAV(testRow{"r1", "a", 1})
	if stats := mergeAttributeViews(base, winner, loser); 1 != stats.RowsRemoved {
		t.Fatalf("stats %+v", stats)
	}
	if got := testItems(winner); !slices.Equal(got, []string{"r1"}) || !slices.Equal(winner.Views[0].ItemIDs, []string{"r1"}) {
		t.Fatalf("items = %v view = %v", got, winner.Views[0].ItemIDs)
	}

	// Deleted on the winning device: not brought back.
	winner = testAV(testRow{"r1", "a", 1})
	loser = testAV(testRow{"r1", "a", 1}, testRow{"r2", "b", 1})
	if stats := mergeAttributeViews(base, winner, loser); stats.changed() {
		t.Fatalf("stats %+v", stats)
	}
	if got := testItems(winner); !slices.Equal(got, []string{"r1"}) {
		t.Fatalf("items = %v", got)
	}
}

func TestModsAttributeViewSyncMergeEditBeatsDelete(t *testing.T) {
	base := testAV(testRow{"r1", "a", 1}, testRow{"r2", "b", 1})
	winner := testAV(testRow{"r1", "a", 1})
	loser := testAV(testRow{"r1", "a", 1}, testRow{"r2", "b edited", 9})
	mergeAttributeViews(base, winner, loser)
	if "b edited" != testNote(winner, "r2") {
		t.Fatalf("r2 note = %q", testNote(winner, "r2"))
	}
}

func TestModsAttributeViewSyncMergeNewestCellWins(t *testing.T) {
	base := testAV(testRow{"r1", "a", 1}, testRow{"r2", "b", 1})
	winner := testAV(testRow{"r1", "laptop old", 3}, testRow{"r2", "laptop new", 8})
	loser := testAV(testRow{"r1", "work new", 7}, testRow{"r2", "work old", 4})
	stats := mergeAttributeViews(base, winner, loser)
	if "work new" != testNote(winner, "r1") || "laptop new" != testNote(winner, "r2") || 1 != stats.CellsTaken {
		t.Fatalf("r1 %q r2 %q stats %+v", testNote(winner, "r1"), testNote(winner, "r2"), stats)
	}
}

func TestModsAttributeViewSyncMergeWithoutBaseKeepsEverything(t *testing.T) {
	winner := testAV(testRow{"r1", "a", 1}, testRow{"w2", "x", 2})
	loser := testAV(testRow{"r1", "a", 1}, testRow{"l3", "y", 2})
	stats := mergeAttributeViews(nil, winner, loser)
	if got := testItems(winner); !slices.Equal(got, []string{"l3", "r1", "w2"}) || 0 != stats.RowsRemoved {
		t.Fatalf("items = %v stats %+v", got, stats)
	}
}

func TestModsAttributeViewSyncMergeAddsNewField(t *testing.T) {
	base := testAV(testRow{"r1", "a", 1})
	winner := testAV(testRow{"r1", "a", 1})
	loser := testAV(testRow{"r1", "a", 1})
	loser.KeyValues = append(loser.KeyValues, &av.KeyValues{Key: &av.Key{ID: "k-new", Name: "Logged", Type: av.KeyTypeCheckbox},
		Values: []*av.Value{{ID: "c-r1", KeyID: "k-new", BlockID: "r1", Type: av.KeyTypeCheckbox, UpdatedAt: 5, Checkbox: &av.ValueCheckbox{Checked: true}}}})
	stats := mergeAttributeViews(base, winner, loser)
	if 1 != stats.KeysAdded || 3 != len(winner.KeyValues) || 1 != len(winner.KeyValues[2].Values) {
		t.Fatalf("stats %+v keys %d", stats, len(winner.KeyValues))
	}
}

func TestModsAttributeViewSyncMergeOnlyGlobalDatabases(t *testing.T) {
	for path, want := range map[string]bool{
		"/storage/av/20261102161906-tn6rh9u.json":     true,
		"/storage/av/sub/20261102161906-tn6rh9u.json": false,
		"/20261209124941-xih1oqd/storage/av/x.json":   false,
		"/storage/petal/my-siyuan-mods/checkin.json":  false,
		"/storage/av/20261102161906-tn6rh9u.json.tmp": false,
	} {
		if _, ok := globalAVSyncPath(path); ok != want {
			t.Errorf("%s: got %t", path, ok)
		}
	}
}
