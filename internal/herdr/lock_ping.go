//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package herdr

import "io"

func lockSocket(path string) (io.Closer, error) {
	return claimByPing(path)
}
