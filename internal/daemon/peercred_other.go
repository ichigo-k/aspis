//go:build !linux

package daemon

import (
	"errors"
	"net"
)

// aspd targets Linux. Elsewhere callers cannot be identified, so every
// connection is refused (default deny); tests inject PeerUID.
func peerUID(net.Conn) (int, error) {
	return -1, errors.New("peer credentials are only supported on linux")
}
