package main

import (
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
)

type proxyRule struct {
	Peer string `json:"peer"`
	Host string `json:"host"`
}

const ruleFile = "/var/packages/NekoPod/etc/https-proxy.json"

// The rule is optional, NAS-local and provisioned by root. Never infer trust
// from X-Forwarded-For, a private subnet, or a caller-supplied host.
func readRule(path string) proxyRule {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return proxyRule{}
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 2048 || st.Mode().Perm()&0022 != 0 {
		return proxyRule{}
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return proxyRule{}
	}
	var r proxyRule
	d := json.NewDecoder(io.LimitReader(f, 2049))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF {
		return proxyRule{}
	}
	return r
}
func (p proxyRule) matches(env func(string) string) bool {
	peer, e := netip.ParseAddr(p.Peer)
	if e != nil || peer.Zone() != "" || !(peer.IsPrivate() || peer.IsLoopback()) {
		return false
	}
	remote, e := netip.ParseAddr(env("REMOTE_ADDR"))
	if e != nil || peer.Unmap() != remote.Unmap() {
		return false
	}
	u, e := url.Parse("https://" + p.Host)
	return e == nil && u.Hostname() != "" && u.Host == p.Host && u.User == nil && !strings.ContainsAny(p.Host, "*,/ ?#@") &&
		env("REQUEST_SCHEME") == "http" && env("HTTP_HOST") == p.Host &&
		env("HTTP_X_FORWARDED_HOST") == p.Host && env("HTTP_X_FORWARDED_PROTO") == "https"
}
func secure(env func(string) string) bool {
	domain := domainHost(env("HTTP_HOST"))
	if env("HTTPS") == "on" || env("REQUEST_SCHEME") == "https" {
		return domain || localEndpoint(env, net.InterfaceAddrs, 443)
	}
	return domain && readRule(ruleFile).matches(env)
}
