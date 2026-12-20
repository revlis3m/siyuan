// revlis3m mods: merge databases (attribute views) changed on two devices between syncs.
//
// SiYuan's sync resolves a conflicted file by keeping one whole version and moving the other into the sync
// history. For a database that means every row added on the losing device disappears from it. Here, after a
// sync, each database file that has such a history copy is merged three ways: the version both devices last
// agreed on (the snapshot named by refs/latest-sync before the sync), the version that won, and the one that
// lost. Rows added on either side are kept, rows deleted on one side stay deleted (unless the other side edited
// them since), and each cell keeps its most recent edit. The merged file is saved and pushed by the next sync.

package model

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/siyuan-note/dejavu"
	"github.com/siyuan-note/dejavu/entity"
	"github.com/siyuan-note/logging"
	"github.com/siyuan-note/siyuan/kernel/av"
	"github.com/siyuan-note/siyuan/kernel/cache"
	"github.com/siyuan-note/siyuan/kernel/util"
)

var (
	avMergeBaseMu sync.Mutex
	avMergeBase   string // index ID of the last snapshot this device and the cloud agreed on
)

// rememberAVMergeBase records refs/latest-sync before a sync rewrites it.
func rememberAVMergeBase(repo *dejavu.Repo) {
	if nil == repo {
		return
	}
	data, err := os.ReadFile(filepath.Join(repo.Path, "refs", "latest-sync"))
	if nil != err {
		return
	}
	avMergeBaseMu.Lock()
	avMergeBase = strings.TrimSpace(string(data))
	avMergeBaseMu.Unlock()
}

func globalAVSyncPath(path string) (avID string, ok bool) {
	if !strings.HasPrefix(path, "/storage/av/") || !strings.HasSuffix(path, ".json") || strings.Count(path, "/") != 3 {
		return "", false
	}
	return strings.TrimSuffix(filepath.Base(path), ".json"), true
}

// mergeSyncedAttributeViews merges the databases the sync moved to history. Merged paths are added to the
// result's upserts so the usual reload and reindex run for them.
func mergeSyncedAttributeViews(mergeResult *dejavu.MergeResult) {
	if nil == mergeResult || 1 > len(mergeResult.HistoryPaths) {
		return
	}
	var paths []string
	for _, p := range mergeResult.HistoryPaths {
		if _, ok := globalAVSyncPath(p); ok {
			paths = append(paths, p)
		}
	}
	if 1 > len(paths) {
		return
	}
	avMergeBaseMu.Lock()
	baseID := avMergeBase
	avMergeBaseMu.Unlock()
	baseFiles := map[string][]byte{}
	if "" != baseID {
		if repo, err := newRepository(); nil == err {
			if idx, idxErr := repo.GetIndex(baseID); nil == idxErr {
				if files, filesErr := repo.GetFiles(idx); nil == filesErr {
					for _, f := range files {
						if slices.Contains(paths, f.Path) {
							if data, openErr := repo.OpenFile(f); nil == openErr {
								baseFiles[f.Path] = data
							}
						}
					}
				}
			}
		}
	}

	historyDir := filepath.Join(util.HistoryDir, mergeResult.Time.Format("2006-01-02-150405")+"-sync")
	merged := 0
	for _, p := range paths {
		avID, _ := globalAVSyncPath(p)
		if !filepathExists(filepath.Join(util.DataDir, "storage", "av", avID+".json")) {
			continue // deleted here: nothing to merge into
		}
		loserData, err := os.ReadFile(filepath.Join(historyDir, filepath.FromSlash(p)))
		if nil != err {
			logging.LogWarnf("mods av merge: no history copy for [%s]: %s", p, err)
			continue
		}
		loser, err := av.ParseAttributeViewData(avID, loserData)
		if nil != err {
			logging.LogWarnf("mods av merge: parse history copy [%s] failed: %s", p, err)
			continue
		}
		var base *av.AttributeView
		if data, ok := baseFiles[p]; ok {
			base, _ = av.ParseAttributeViewData(avID, data)
		}
		cache.RemoveAVData(avID)
		winner, err := av.ParseAttributeView(avID)
		if nil != err {
			logging.LogWarnf("mods av merge: parse [%s] failed: %s", p, err)
			continue
		}
		stats := mergeAttributeViews(base, winner, loser)
		if !stats.changed() {
			continue
		}
		if err = av.SaveAttributeView(winner); nil != err {
			logging.LogErrorf("mods av merge: save [%s] failed: %s", p, err)
			continue
		}
		cache.RemoveAVData(avID)
		merged++
		logging.LogInfof("mods av merge: [%s] rows added %d, removed %d, cells taken %d, keys added %d (base found: %t)",
			avID, stats.RowsAdded, stats.RowsRemoved, stats.CellsTaken, stats.KeysAdded, nil != base)
		if !slices.ContainsFunc(mergeResult.Upserts, func(f *entity.File) bool { return f.Path == p }) {
			mergeResult.Upserts = append(mergeResult.Upserts, &entity.File{Path: p})
		}
	}
	if 0 < merged {
		// The merged files are local changes now: send them to the other devices soon.
		planSyncAfter(15 * time.Second)
	}
}

func filepathExists(p string) bool {
	_, err := os.Stat(p)
	return nil == err
}

type avMergeStats struct {
	RowsAdded, RowsRemoved, CellsTaken, KeysAdded int
}

func (s avMergeStats) changed() bool {
	return 0 < s.RowsAdded+s.RowsRemoved+s.CellsTaken+s.KeysAdded
}

type avCells map[string]map[string]*av.Value // key ID → item ID → value

func avCellsOf(a *av.AttributeView) (cells avCells, items map[string]bool) {
	cells, items = avCells{}, map[string]bool{}
	if nil == a {
		return
	}
	for _, kv := range a.KeyValues {
		if nil == kv || nil == kv.Key {
			continue
		}
		m := map[string]*av.Value{}
		for _, v := range kv.Values {
			if nil == v {
				continue
			}
			m[v.BlockID] = v
			if av.KeyTypeBlock == kv.Key.Type {
				items[v.BlockID] = true
			}
		}
		cells[kv.Key.ID] = m
	}
	return
}

// rowEditedSince: some cell of the item is newer in `side` than in `base` (or absent from base).
func rowEditedSince(side, base avCells, item string) bool {
	for keyID, vals := range side {
		v := vals[item]
		if nil == v {
			continue
		}
		b := base[keyID][item]
		if nil == b || v.UpdatedAt > b.UpdatedAt {
			return true
		}
	}
	return false
}

// mergeAttributeViews merges `loser` into `winner` (in place) using `base` (nil: unknown, then nothing is
// treated as deleted and rows of both sides are kept).
func mergeAttributeViews(base, winner, loser *av.AttributeView) (stats avMergeStats) {
	if nil == winner || nil == loser {
		return
	}
	bCells, bItems := avCellsOf(base)
	wCells, wItems := avCellsOf(winner)
	lCells, lItems := avCellsOf(loser)
	haveBase := nil != base

	// Keys (fields) added on the losing side.
	bKeys := map[string]bool{}
	if haveBase {
		for _, kv := range base.KeyValues {
			if nil != kv && nil != kv.Key {
				bKeys[kv.Key.ID] = true
			}
		}
	}
	for _, kv := range loser.KeyValues {
		if nil == kv || nil == kv.Key {
			continue
		}
		if _, ok := wCells[kv.Key.ID]; ok || bKeys[kv.Key.ID] {
			continue
		}
		winner.KeyValues = append(winner.KeyValues, &av.KeyValues{Key: kv.Key})
		if !slices.Contains(winner.KeyIDs, kv.Key.ID) && 0 < len(winner.KeyIDs) {
			winner.KeyIDs = append(winner.KeyIDs, kv.Key.ID)
		}
		wCells[kv.Key.ID] = map[string]*av.Value{}
		stats.KeysAdded++
	}

	// Which items end up in the merged database.
	keep := map[string]bool{}
	var added []string
	for item := range wItems {
		if lItems[item] || !haveBase || !bItems[item] {
			keep[item] = true // in both, unknown base, or new on the winning side
			continue
		}
		// In base, deleted on the losing side: stays only if the winning side edited it since.
		if rowEditedSince(wCells, bCells, item) {
			keep[item] = true
		}
	}
	for item := range lItems {
		if wItems[item] {
			continue
		}
		if !haveBase || !bItems[item] || rowEditedSince(lCells, bCells, item) {
			keep[item] = true // new on the losing side (or deleted on the winning side but edited since)
			added = append(added, item)
		}
	}
	slices.Sort(added)

	// Cells: for kept items, the most recent edit of each field.
	for _, kv := range winner.KeyValues {
		if nil == kv || nil == kv.Key {
			continue
		}
		keyID := kv.Key.ID
		wVals := wCells[keyID]
		lVals := lCells[keyID]
		var out []*av.Value
		for _, v := range kv.Values {
			if nil == v || !keep[v.BlockID] {
				continue
			}
			if l := lVals[v.BlockID]; nil != l && l.UpdatedAt > v.UpdatedAt {
				out = append(out, l)
				stats.CellsTaken++
				continue
			}
			out = append(out, v)
		}
		for item, l := range lVals {
			if !keep[item] || nil != wVals[item] {
				continue
			}
			// Only on the losing side: new there, or the winning side cleared it before the loser's edit.
			if b := bCells[keyID][item]; haveBase && nil != b && l.UpdatedAt <= b.UpdatedAt && wItems[item] {
				continue // cleared on the winning side, untouched on the losing side
			}
			out = append(out, l)
			if wItems[item] {
				stats.CellsTaken++
			}
		}
		kv.Values = out
	}
	for item := range wItems {
		if !keep[item] {
			stats.RowsRemoved++
		}
	}
	stats.RowsAdded = len(added)

	// Views: drop removed items, add new ones (after the items the losing side had before them, else at the end).
	lViews := map[string]*av.View{}
	for _, v := range loser.Views {
		if nil != v {
			lViews[v.ID] = v
		}
	}
	for _, view := range winner.Views {
		if nil == view {
			continue
		}
		lv := lViews[view.ID]
		if 1 > len(view.ItemIDs) && (nil == lv || 1 > len(lv.ItemIDs)) {
			continue // this view keeps no item list
		}
		ids := slices.DeleteFunc(slices.Clone(view.ItemIDs), func(id string) bool { return !keep[id] })
		var order []string
		if nil != lv {
			order = lv.ItemIDs
		}
		for _, item := range added {
			if slices.Contains(ids, item) {
				continue
			}
			pos := len(ids)
			if i := slices.Index(order, item); 0 < i {
				if j := slices.Index(ids, order[i-1]); 0 <= j {
					pos = j + 1
				}
			}
			ids = slices.Insert(ids, pos, item)
		}
		if 0 < stats.RowsAdded+stats.RowsRemoved {
			view.ItemIDs = ids
			view.GroupCreated = 0 // groups are rebuilt from the items
		}
	}
	return
}
