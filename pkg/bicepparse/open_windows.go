//go:build windows

package bicepparse

import "os"

// openRootFileReadOnly opens a file beneath root in read-only mode on Windows.
func openRootFileReadOnly(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY, 0)
}
