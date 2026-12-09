//go:build unix

package vault

import (
	"errors"
	"os"
	"syscall"
)

// flockFile takes an exclusive advisory lock on f, waiting for other
// processes. A filesystem without flock leaves the journal with its
// in-process lock only.
func flockFile(f *os.File) {
	for {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); !errors.Is(err, syscall.EINTR) {
			return
		}
	}
}

func funlockFile(f *os.File) {
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
