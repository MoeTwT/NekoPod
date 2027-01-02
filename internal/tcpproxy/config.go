// Package tcpproxy implements the opt-in OCI hook for isolated IPv4 networks.
package tcpproxy

import (
	"errors"
	"net/netip"
	"strings"
)

const Annotation = "io.nekopod.transparent-tcp.v1"

type Config struct {
	Scheme   string
	Upstream netip.AddrPort
	Bypass   []netip.Prefix
}

// The annotation is passed across a privilege boundary. Parse it again in the
// hook. Never resolve names or allow arbitrary arguments in the firewall rules.
func Parse(value string) (Config, error) {
	var c Config
	endpoint, list, ok := strings.Cut(value, "|")
	scheme, addr, _ := strings.Cut(endpoint, "://")
	ap, e := netip.ParseAddrPort(addr)
	ip := ap.Addr()
	if !ok || e != nil || ap.Port() == 0 || ap.String() != addr || !ip.Is4() || !ip.IsGlobalUnicast() || ip.As4()[0] == 0 || (scheme != "http" && scheme != "socks5" && scheme != "socks5h") {
		return c, errors.New("透明代理需使用 HTTP CONNECT 或 SOCKS5 的 IPv4 地址和端口，不能含凭据")
	}
	c.Scheme, c.Upstream = scheme, ap
	if list == "" {
		return c, nil
	}
	entries := strings.Split(list, ",")
	if len(entries) > 32 || len(list) > 1024 {
		return Config{}, errors.New("透明代理最多支持 32 条绕过规则")
	}
	for _, item := range entries {
		if !strings.Contains(item, "/") {
			item += "/32"
		}
		p, e := netip.ParsePrefix(item)
		if e != nil || !p.Addr().Is4() || p.Bits() == 0 || p.Masked() != p {
			return Config{}, errors.New("透明代理绕过列表只接受 IPv4 地址或规范的 IPv4 网段，不能使用域名或 /0")
		}
		c.Bypass = append(c.Bypass, p)
	}
	return c, nil
}
