//go:build !windows

package bicepparse

import (
	"os"
	"syscall"
)

// openRootFileReadOnly opens a file beneath root using O_NONBLOCK so FIFOs or
// device nodes fail immediately instead of blocking before Stat checks.
func openRootFileReadOnly(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
