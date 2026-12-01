//go:build linux

package httpserver

import (
	"net"

	"golang.org/x/sys/unix"
)

// tcpClose is TCP_CLOSE of the kernel's socket states (include/net/tcp_states.h).
const tcpClose = 7

// readQueue reads the connection's send queue: the bytes the peer has not
// acknowledged (SIOCOUTQ: unsent plus unacknowledged) and whether the socket is
// still open (TCP_INFO). A socket the peer has reset is TCP_CLOSE, and SIOCOUTQ
// then keeps the count it had: nothing will acknowledge those bytes any more.
// ok is false when the queue cannot be read; the caller then treats the
// connection as drained.
func readQueue(c *net.TCPConn) (q sendQueue, ok bool) {
	rc, err := c.SyscallConn()
	if err != nil {
		return q, false
	}
	var ioErr error
	if err := rc.Control(func(fd uintptr) {
		var info *unix.TCPInfo
		if info, ioErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO); ioErr != nil {
			return
		}
		q.closed = info.State == tcpClose
		q.bytes, ioErr = unix.IoctlGetInt(int(fd), unix.TIOCOUTQ)
	}); err != nil || ioErr != nil {
		return sendQueue{}, false
	}
	return q, true
}

// resetOnClose: the pods are Linux, where SO_LINGER 0 sends an RST at once.
const resetOnClose = true
