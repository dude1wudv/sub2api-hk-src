package service

import "golang.org/x/sys/windows"

// Windows cannot fsync a directory opened read-only. Request a write-through
// rename after the producer has flushed and closed the temporary file.
func publishTrafficSpoolFile(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func syncTrafficSpoolDirectory(string) error { return nil }
