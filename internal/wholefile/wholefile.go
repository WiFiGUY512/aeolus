// Package wholefile writes a file whole or not at all.
package wholefile

import "os"

// rename is os.Rename, but in a test of one that fails.
var rename = os.Rename

// Write writes a file whole or not at all: beside it, as path + ".new",
// then renamed over it, so a reader finds the file as it was or the new
// one, and never a part of either. The mode is the new file's: the old
// one's does not carry over. Where it fails, the file is left as it was
// and nothing is left beside it. Nothing is synced: after a power cut
// either file may be the one found.
func Write(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
