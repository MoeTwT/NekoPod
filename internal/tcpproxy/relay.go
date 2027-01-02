package tcpproxy

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
)

var denied = errors.New("上游代理未接受 TCP 连接")

// Only send a numeric destination. The client has already resolved the name.
// Preserve any server-first payload read together with the CONNECT response.
func handshake(conn net.Conn, c Config, dst netip.AddrPort) (io.Reader, error) {
	if c.Scheme == "http" {
		if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dst, dst); err != nil {
			return nil, err
		}
		limit := &io.LimitedReader{R: conn, N: 16384}
		r := bufio.NewReader(limit)
		resp, e := http.ReadResponse(r, &http.Request{Method: "CONNECT"})
		if e != nil || resp.StatusCode != 200 {
			return nil, denied
		}
		return io.MultiReader(io.LimitReader(r, int64(r.Buffered())), conn), nil
	}
	var reply [4]byte
	if _, e := conn.Write([]byte{5, 1, 0}); e != nil {
		return nil, e
	}
	if _, e := io.ReadFull(conn, reply[:2]); e != nil || reply[0] != 5 || reply[1] != 0 {
		return nil, denied
	}
	req := append([]byte{5, 1, 0, 1}, dst.Addr().AsSlice()...)
	if _, e := conn.Write(binary.BigEndian.AppendUint16(req, dst.Port())); e != nil {
		return nil, e
	}
	if _, e := io.ReadFull(conn, reply[:]); e != nil || reply[0] != 5 || reply[1] != 0 || reply[2] != 0 {
		return nil, denied
	}
	n := 0
	switch reply[3] {
	case 1:
		n = 4
	case 4:
		n = 16
	case 3:
		if _, e := io.ReadFull(conn, reply[:1]); e != nil || reply[0] == 0 {
			return nil, denied
		}
		n = int(reply[0])
	default:
		return nil, denied
	}
	_, e := io.CopyN(io.Discard, conn, int64(n+2))
	return conn, e
}

func relay(client *net.TCPConn, c Config, dst netip.AddrPort) {
	defer client.Close()
	// This process lives in the container's netns. There is no direct fallback.
	up, e := net.DialTimeout("tcp4", c.Upstream.String(), 8*time.Second)
	if e != nil {
		return
	}
	defer up.Close()
	if up.SetDeadline(time.Now().Add(10*time.Second)) != nil {
		return
	}
	reader, e := handshake(up, c, dst)
	if e != nil || up.SetDeadline(time.Time{}) != nil {
		return
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = io.Copy(up, client)
		_ = up.(*net.TCPConn).CloseWrite()
	}()
	_, _ = io.Copy(client, reader)
	_ = client.CloseWrite()
	// Bound half-open connections if the peer stops responding.
	_ = client.SetReadDeadline(time.Now().Add(30 * time.Second))
	_ = up.SetWriteDeadline(time.Now().Add(30 * time.Second))
	<-finished
}
