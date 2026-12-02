// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func libraryTree(name, title string) Tree {
	return Tree{Schema: "netpulse.playbook/2", Name: name, Start: "a", Nodes: []Node{
		{ID: "a", Type: "probe", Title: title, Action: "health", Routes: []Route{{Next: "b"}}},
		{ID: "b", Type: "ending", Title: "收尾", Steps: []string{"交接"}},
	}}
}
func jsonTree(t Tree) json.RawMessage { raw, _ := json.Marshal(t); return raw }

func TestLibraryPreservesConflictsReceiptsAndLaterEdits(t *testing.T) {
	lib := Library{t.TempDir()}
	first, second := libraryTree("现场", "初查"), libraryTree("现场", "复查")
	add := func(trees []json.RawMessage, legacy bool, base string) LibraryResult {
		t.Helper()
		r, err := lib.Merge(trees, legacy, base)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	builtins, err := BuiltinTrees()
	if err != nil {
		t.Fatal(err)
	}
	batch := []json.RawMessage{jsonTree(first), jsonTree(second), jsonTree(first), jsonTree(builtins[0]), json.RawMessage(`{"name":"broken"}`)}
	result := add(batch, true, "")
	if len(result.Names) != 2 || result.Names[1] != "现场（副本 2）" || result.Duplicates != 2 || len(result.Issues) != 1 {
		t.Fatal(result)
	}
	result = add(batch, false, "")
	if len(result.Names) != 0 || result.Duplicates != 4 {
		t.Fatal(result)
	}
	edit := libraryTree("现场", "更新后")
	add([]json.RawMessage{jsonTree(edit)}, false, Digest(first))
	if _, err := lib.Merge([]json.RawMessage{jsonTree(first)}, false, Digest(first)); err == nil {
		t.Fatal("stale edit overwrote current copy")
	}
	result = add(batch, true, "")
	if result.Duplicates != 4 || len(result.Names) != 0 {
		t.Fatal(result)
	}
	fresh, err := (Library{lib.Dir}).List()
	if err != nil || len(fresh) != 2 || fresh[0].Nodes[0].Title != "更新后" || fresh[1].Nodes[0].Title != "复查" {
		t.Fatal(fresh, err)
	}
}

func TestLibraryConcurrentClientsAndReadFailure(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := (Library{dir}).Merge([]json.RawMessage{jsonTree(libraryTree(fmt.Sprintf("现场%d", i), "查"))}, false, "")
			if err != nil || len(r.Names) != 1 {
				t.Error(r, err)
			}
		}(i)
	}
	wg.Wait()
	trees, err := (Library{dir}).List()
	if err != nil || len(trees) != 8 {
		t.Fatal(len(trees), err)
	}
	path := filepath.Join(dir, "playbook-library.json")
	if err = os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, e := (Library{dir}).Merge([]json.RawMessage{jsonTree(trees[0])}, true, ""); e == nil || len(got.Names) != 0 {
		t.Fatal(got, e)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "damaged" {
		t.Fatal("corrupt source was overwritten")
	}
}
