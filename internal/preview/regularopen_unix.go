//go:build unix

package preview

import (
	"os"
	"syscall"
)

// A FIFO swapped in after Stat must not block OpenFile before the type can
// be checked on the opened handle. O_NONBLOCK does not affect regular files.
const regularOpenFlags = os.O_RDONLY | syscall.O_NONBLOCK
