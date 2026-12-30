//go:build !windows

package aof

import (
	"errors"
	"os"
	"syscall"
)

// lock makes sure only one server uses the file. The OS drops it when the
// process ends, also after a crash, so it never has to be cleaned up.
func lock(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK {
		return errors.New("another server is using it")
	}
	return err
}
