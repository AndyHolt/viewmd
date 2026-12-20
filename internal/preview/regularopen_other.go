//go:build !unix

package preview

import "os"

const regularOpenFlags = os.O_RDONLY
