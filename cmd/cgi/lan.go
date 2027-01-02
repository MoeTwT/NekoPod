package main

import (
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// A browser may use the DSM HTTP listener directly on an attached LAN.
// Host and Origin alone are caller-controlled. Pin both to the accepted
// connection and confirm its subnet using the NAS interface addresses.
func directLAN(env func(string) string, addresses func() ([]net.Addr, error)) bool {
	if env("REQUEST_SCHEME") != "http" || env("HTTPS") == "on" || env("QUERY_STRING") != "" {
		return false
	}
	return env("HTTP_ORIGIN") == "http://"+env("HTTP_HOST") && localEndpoint(env, addresses, 80)
}
func localEndpoint(env func(string) string, addresses func() ([]net.Addr, error), defaultPort uint64) bool {
	for _, header := range []string{"HTTP_FORWARDED", "HTTP_X_FORWARDED_FOR", "HTTP_X_FORWARDED_HOST", "HTTP_X_FORWARDED_PROTO", "HTTP_X_FORWARDED_PORT", "HTTP_X_REAL_IP", "HTTP_VIA"} {
		if env(header) != "" {
			return false
		}
	}
	local, e := netip.ParseAddr(env("SERVER_ADDR"))
	if e != nil || local.Zone() != "" {
		return false
	}
	local = local.Unmap()
	peer, e := netip.ParseAddr(env("REMOTE_ADDR"))
	if e != nil || peer.Zone() != "" {
		return false
	}
	peer = peer.Unmap()
	if !local.IsPrivate() || !peer.IsPrivate() || peer == local {
		return false
	}
	port, e := strconv.ParseUint(env("SERVER_PORT"), 10, 16)
	if e != nil || port == 0 {
		return false
	}
	host := netip.AddrPortFrom(local, uint16(port)).String()
	if port == defaultPort {
		host = local.String()
		if local.Is6() {
			host = "[" + host + "]"
		}
	}
	if env("HTTP_HOST") != host {
		return false
	}
	addrs, e := addresses()
	if e != nil {
		return false
	}
	for _, addr := range addrs {
		prefix, e := netip.ParsePrefix(addr.String())
		if e == nil && prefix.Addr() == local && prefix.Bits() > 0 && prefix.Contains(peer) {
			return true
		}
	}
	return false
}

// An HTTPS proxy rule must not make public IP literals valid destinations.
// Require a DNS name with a non-numeric final label, or a direct LAN socket.
var dnsLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func domainHost(host string) bool {
	u, e := url.Parse("https://" + host)
	if e != nil || host == "" || u.Host != host || u.User != nil || strings.HasSuffix(host, ":") {
		return false
	}
	name := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	if _, e := netip.ParseAddr(name); e == nil {
		return false
	}
	parts := strings.Split(name, ".")
	for _, part := range parts {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}
	last := parts[len(parts)-1]
	if _, e := strconv.ParseUint(last, 0, 64); e == nil {
		return false
	}
	return strings.Trim(last, "0123456789") != ""
}
