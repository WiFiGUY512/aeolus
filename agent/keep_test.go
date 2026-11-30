package agent

import (
	"io/fs"
	"strings"
	"testing"
)

// Every file the agent puts on an AP is kept over a sysupgrade (its keep.d
// list). One that is not is gone after the upgrade, yet the agent's own
// record of its bundle is kept, so it takes itself for whole and runs
// without the file until the next agent release: aeolus-shell (0198), the
// AP's terminal, was left out so.
func TestKeepListHoldsEveryFile(t *testing.T) {
	raw, err := Files.ReadFile("files/lib/upgrade/keep.d/aeolus")
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	var dirs []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasSuffix(line, "/"):
			dirs = append(dirs, line)
		default:
			kept[line] = true
		}
	}
	n := 0
	err = fs.WalkDir(Files, "files", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		place := strings.TrimPrefix(p, "files")
		if kept[place] {
			return nil
		}
		for _, dir := range dirs {
			if strings.HasPrefix(place, dir) {
				return nil
			}
		}
		t.Errorf("%s is not kept over a sysupgrade: add it to /lib/upgrade/keep.d/aeolus", place)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 40 {
		t.Fatalf("only %d agent files found", n)
	}
}
