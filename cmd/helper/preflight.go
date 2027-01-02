package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"syscall"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

// Bind and immediately release, never listen or send traffic. Podman NAT
// rules can exist without a listening socket, so check engine state too.
func checkBinding(p engine.Binding) error {
	kind := syscall.SOCK_STREAM
	if p.Protocol == "udp" {
		kind = syscall.SOCK_DGRAM
	}
	fd, e := syscall.Socket(syscall.AF_INET, kind|syscall.SOCK_CLOEXEC, 0)
	if e != nil {
		return e
	}
	defer syscall.Close(fd)
	addr := &syscall.SockaddrInet4{Port: p.HostPort}
	if p.Loopback {
		addr.Addr = [4]byte{127, 0, 0, 1}
	}
	return syscall.Bind(fd, addr)
}
func preflight(owner string, s engine.Snapshot, p compose.Plan) error {
	for _, v := range p.Services {
		if e := shares.checkRequest(v.Request); e != nil {
			return fmt.Errorf("%s: %w", v.Name, e)
		}
		if e := s.Limits.Check(v.Request); e != nil {
			return fmt.Errorf("%s: %w", v.Name, e)
		}
		for _, c := range s.Containers {
			if c.Owner != owner && slices.Contains(c.Names, v.Request.Target) {
				return fmt.Errorf("容器名冲突: %s", v.Request.Target)
			}
		}
		for _, b := range v.Request.Managed.Ports {
			own := false
			for _, c := range s.Containers {
				for _, port := range c.Ports {
					if port.HostPort != b.HostPort || port.Protocol != "" && !strings.EqualFold(port.Protocol, b.Protocol) {
						continue
					}
					if owner != "" && c.Owner == owner {
						own = own || c.State == "running" && ((port.HostIP == "127.0.0.1") == b.Loopback)
						continue
					}
					return fmt.Errorf("%s 的 %d/%s 已被其他容器占用", v.Name, b.HostPort, b.Protocol)
				}
			}
			if !own {
				if e := checkBinding(b); e != nil {
					if errors.Is(e, syscall.EADDRINUSE) {
						return fmt.Errorf("%s 的 %d/%s 已被 NAS 上的其他服务占用", v.Name, b.HostPort, b.Protocol)
					}
					return fmt.Errorf("无法检查 %d/%s: %w", b.HostPort, b.Protocol, e)
				}
			}
		}
	}
	return nil
}
