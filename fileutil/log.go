package fileutil

import (
	"fmt"
	"log"
	"os"
)

// OpenLog opens the log file at path for appending, first moving a file
// larger than limit bytes to path+".1" (one generation, replaced each time).
// Call it once at startup: rotating only then means a session never loses its
// own lines. path's directory must exist.
//
// The file is 0600 (a log records server names, logins and errors).
// OpenFile's mode applies only at create, so a log (or its .1) left 0644 by
// an older build is narrowed here — capped at 0600, never widened to it. On
// Windows Chmod only toggles read-only, which the owner bits preserve.
//
// Rotating and narrowing are best effort, but not silent: each failure is
// written to the opened log itself, in the standard logger's format, so a
// log still 0644, or one growing past limit because .1 can't be replaced (a
// file held open on Windows), leaves a trace for whoever reads it.
func OpenLog(path string, limit int64) (*os.File, error) {
	var warnings []error
	if err := rotateLog(path, limit); err != nil {
		warnings = append(warnings, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err == nil && fi.Mode().Perm()&^0o600 != 0 {
		if err := f.Chmod(fi.Mode().Perm() & 0o600); err != nil {
			warnings = append(warnings, fmt.Errorf("narrowing %s to owner-only: %w", path, err))
		}
	}
	// Regular files only: a directory narrowed to 0600 loses its search bit.
	if fi, err := os.Stat(path + ".1"); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&^0o600 != 0 {
		if err := os.Chmod(path+".1", fi.Mode().Perm()&0o600); err != nil {
			warnings = append(warnings, fmt.Errorf("narrowing %s.1 to owner-only: %w", path, err))
		}
	}
	// Same flags as the standard logger a caller points at f next, so the
	// lines read like every other one in the file.
	w := log.New(f, "", log.LstdFlags)
	for _, err := range warnings {
		w.Printf("log: %v", err)
	}
	return f, nil
}

// rotateLog renames path to path+".1" when larger than limit. A failed rename
// is returned for OpenLog to record; the log just keeps appending.
func rotateLog(path string, limit int64) error {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() <= limit {
		return nil
	}
	if err := Rename(path, path+".1"); err != nil {
		return fmt.Errorf("rotating a %d-byte log: %w", fi.Size(), err)
	}
	return nil
}
