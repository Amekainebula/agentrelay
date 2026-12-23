//go:build !(windows && (amd64 || arm64))

package fsutil

// moveToTrash reports false on non-Windows platforms so Delete falls back to os.Remove/os.RemoveAll.
func moveToTrash(target string) (bool, error) {
	return false, nil
}
