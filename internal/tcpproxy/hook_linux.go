package tcpproxy

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

type state struct {
	PID         int               `json:"pid"`
	Status      string            `json:"status"`
	Annotations map[string]string `json:"annotations"`
}

// Install an unreferenced chain first. OUTPUT is changed only after every
// rule and the worker are ready. The namespace owns all rules for its lifetime.
func rules(c Config, port int) [][]string {
	const chain = "NEKOPOD_TCP"
	r := [][]string{{"-N", chain}, {"-A", chain, "-d", "127.0.0.0/8", "-j", "RETURN"},
		{"-A", chain, "-p", "tcp", "-d", c.Upstream.Addr().String(), "--dport", strconv.Itoa(int(c.Upstream.Port())), "-j", "RETURN"}}
	for _, ip := range c.Bypass {
		r = append(r, []string{"-A", chain, "-d", ip.String(), "-j", "RETURN"})
	}
	return append(r, []string{"-A", chain, "-p", "tcp", "-j", "DNAT", "--to-destination", "127.0.0.1:" + strconv.Itoa(port)}, []string{"-I", "OUTPUT", "1", "-p", "tcp", "-j", chain})
}

func Hook(input io.Reader) error {
	var s state
	if json.NewDecoder(io.LimitReader(input, 1<<20)).Decode(&s) != nil || s.PID <= 1 || (s.Status != "creating" && s.Status != "created") {
		return errors.New("无效的 OCI 创建状态")
	}
	value := s.Annotations[Annotation]
	c, e := Parse(value)
	if e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	pid, e := unix.PidfdOpen(s.PID, 0)
	if e != nil {
		return e
	}
	life := os.NewFile(uintptr(pid), "pidfd")
	defer life.Close()
	ns, e := os.Open(fmt.Sprintf("/proc/%d/ns/net", s.PID))
	if e != nil {
		return e
	}
	defer ns.Close()
	target, e := ns.Stat()
	if e != nil {
		return e
	}
	for _, path := range []string{"/proc/1/ns/net", "/proc/self/ns/net"} {
		host, e := os.Stat(path)
		if e != nil || os.SameFile(host, target) {
			return errors.New("透明代理需要独立的容器网络")
		}
	}
	// This is a short-lived hook process. Never return the switched thread to
	// the Go scheduler. Child processes and the listener inherit this network.
	runtime.LockOSThread()
	if e = unix.Setns(int(ns.Fd()), unix.CLONE_NEWNET); e != nil {
		return e
	}
	current, e := os.Stat("/proc/thread-self/ns/net")
	if e != nil || !os.SameFile(current, target) {
		return errors.New("容器网络核验失败")
	}
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		return e
	}
	defer l.Close()
	fd, e := l.File()
	if e != nil {
		return e
	}
	defer fd.Close()
	ready, w, e := os.Pipe()
	if e != nil {
		return e
	}
	defer ready.Close()
	defer w.Close()
	worker := exec.Command(exe, "tcp-serve", value)
	worker.Dir = "/"
	worker.Env = []string{"GOMAXPROCS=2"}
	worker.ExtraFiles = []*os.File{life, fd, w}
	worker.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e = worker.Start(); e != nil {
		return e
	}
	w.Close()
	ok := false
	defer func() {
		if !ok {
			_ = worker.Process.Kill()
			_ = worker.Wait()
		}
	}()
	if e = ready.SetReadDeadline(time.Now().Add(3 * time.Second)); e != nil {
		return e
	}
	var ack [1]byte
	if _, e = io.ReadFull(ready, ack[:]); e != nil || ack[0] != 1 {
		return errors.New("透明代理进程未就绪")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	root := filepath.Join(filepath.Dir(exe), "rt")
	for i, rule := range rules(c, l.Addr().(*net.TCPAddr).Port) {
		cmd := exec.CommandContext(ctx, filepath.Join(root, "usr/local/bin/iptables"), append([]string{"-w", "2", "-t", "nat"}, rule...)...)
		cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "XTABLES_LIBDIR=" + filepath.Join(root, "xtables")}
		cmd.Stderr = os.Stderr
		if e = cmd.Run(); e != nil {
			return fmt.Errorf("容器网络规则 %d 失败: %w", i+1, e)
		}
	}
	ok = true
	return worker.Process.Release()
}

func original(conn *net.TCPConn) (netip.AddrPort, error) {
	raw, e := conn.SyscallConn()
	if e != nil {
		return netip.AddrPort{}, e
	}
	var sa unix.RawSockaddrInet4
	n := uint32(unix.SizeofSockaddrInet4)
	var errno unix.Errno
	e = raw.Control(func(fd uintptr) {
		_, _, errno = unix.Syscall6(unix.SYS_GETSOCKOPT, fd, unix.SOL_IP, unix.SO_ORIGINAL_DST, uintptr(unsafe.Pointer(&sa)), uintptr(unsafe.Pointer(&n)), 0)
	})
	if e != nil || errno != 0 || sa.Family != unix.AF_INET || n != unix.SizeofSockaddrInet4 {
		return netip.AddrPort{}, denied
	}
	port := binary.BigEndian.Uint16((*[2]byte)(unsafe.Pointer(&sa.Port))[:])
	ip := netip.AddrFrom4(sa.Addr)
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || port == 0 {
		return netip.AddrPort{}, denied
	}
	return netip.AddrPortFrom(ip, port), nil
}

// The worker is not in the container PID or mount namespace. Drop all groups
// and privileges before accepting any data, and exit with the exact init PID.
func Serve(value string) error {
	c, e := Parse(value)
	if e != nil {
		return e
	}
	if syscall.Setgroups(nil) != nil || syscall.Setgid(65534) != nil || syscall.Setuid(65534) != nil || os.Geteuid() != 65534 {
		return denied
	}
	lfile := os.NewFile(4, "listener")
	l, e := net.FileListener(lfile)
	lfile.Close()
	if e != nil {
		return e
	}
	defer l.Close()
	done := os.NewFile(5, "ready")
	if _, e = done.Write([]byte{1}); e != nil {
		return e
	}
	done.Close()
	go func() {
		for {
			_, err := unix.Poll([]unix.PollFd{{Fd: 3, Events: unix.POLLIN}}, -1)
			if err != unix.EINTR {
				l.Close()
				return
			}
		}
	}()
	slots := make(chan struct{}, 128)
	for {
		conn, e := l.(*net.TCPListener).AcceptTCP()
		if e != nil {
			if errors.Is(e, net.ErrClosed) {
				return nil
			}
			return e
		}
		dst, e := original(conn)
		if e != nil || dst == c.Upstream {
			conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); relay(conn, c, dst) }()
		default:
			conn.Close()
		}
	}
}
