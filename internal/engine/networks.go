package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
)

func bridgeName(n string) bool {
	if !name.MatchString(n) || id.MatchString(n) {
		return false
	}
	switch n {
	case "nekopod", "podman", "default", "bridge", "none", "host", "private", "ns", "slirp4netns", "pasta", "container", "pod":
		return false
	}
	return true
}

func parseNetworks(raw string) ([]Network, error) {
	var rows []struct {
		Network
		IPv6     bool `json:"ipv6_enabled"`
		Internal bool
		Labels   map[string]string
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, err
	}
	out := make([]Network, 0, len(rows))
	for _, r := range rows {
		n := r.Network
		n.Owner = ""
		if owner := r.Labels[ownerLabel]; projectID.MatchString(owner) {
			n.Owner = owner
		}
		n.IPv6Enabled = r.IPv6
		for _, s := range n.Subnets {
			if strings.Contains(s.Subnet, ":") {
				n.IPv6Enabled = true
			}
		}
		// Unknown labels may belong to another orchestrator. Never adopt it.
		n.Editable = bridgeName(n.Name) && id.MatchString(n.Id) && n.Driver == "bridge" && !r.Internal && len(r.Labels) == 0
		out = append(out, n)
	}
	return out, nil
}

func Networks(ctx context.Context) ([]Network, error) {
	raw, err := Run(ctx, nil, "network", "ls", "--format", "json")
	if err == nil {
		if nets, err := parseNetworks(raw); err == nil {
			return nets, nil
		}
	}
	return nil, errors.New("无法读取本机网络，请刷新后重试")
}

func (q Request) bridgeArgs() ([]string, error) {
	if !bridgeName(q.Target) {
		return nil, errors.New("请使用其他网络名称，不能使用保留名称或网络 ID")
	}
	if !q.IPv6 && (q.IPv6Subnet != "" || q.IPv6Gateway != "") {
		return nil, ErrInvalid
	}
	args := []string{"network", "create", "--driver", "bridge"}
	if q.IPv6 {
		args = append(args, "--ipv6")
	}
	for i, pair := range [][2]string{{q.Network, q.Gateway}, {q.IPv6Subnet, q.IPv6Gateway}} {
		cidr, gateway := pair[0], pair[1]
		if cidr == "" {
			if gateway != "" {
				return nil, errors.New("指定网关时也要填写对应的子网")
			}
			continue
		}
		p, err := netip.ParsePrefix(cidr)
		if err != nil || p != p.Masked() {
			return nil, errors.New("请填写以网络地址开头的 CIDR 子网")
		}
		if i == 0 {
			if !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 {
				return nil, errors.New("IPv4 请使用 /16 至 /30 的私有网段")
			}
		} else if !p.Addr().Is6() || p.Addr().As16()[0] != 0xfd || p.Bits() != 64 {
			return nil, errors.New("IPv6 请使用 fd 开头的 /64 子网")
		}
		args = append(args, "--subnet", p.String())
		// Podman pairs repeated --gateway flags with subnets by index.
		// Fill a missing IPv4 gateway before supplying an IPv6 gateway.
		if gateway == "" && i == 0 && q.IPv6Gateway != "" {
			gateway = p.Addr().Next().String()
		}
		if gateway != "" {
			g, err := netip.ParseAddr(gateway)
			if err != nil || g.Zone() != "" || !p.Contains(g) || g == p.Addr() || (g.Is4() && !p.Contains(g.Next())) {
				return nil, errors.New("网关必须是对应子网内的可用地址")
			}
			args = append(args, "--gateway", g.String())
		}
	}
	return append(args, q.Target), nil
}

// BridgeArgs checks routes as well as inactive networks. Podman's automatic
// allocation considers interface addresses, but can miss a VPN route.
func BridgeArgs(ctx context.Context, q Request) ([]string, error) {
	if _, err := q.bridgeArgs(); err != nil {
		return nil, err
	}
	nets, err := Networks(ctx)
	if err != nil {
		return nil, err
	}
	var used []netip.Prefix
	for _, n := range nets {
		if n.Name == q.Target {
			return nil, errors.New("网络名称已存在")
		}
		for _, s := range n.Subnets {
			p, err := netip.ParsePrefix(s.Subnet)
			if err != nil {
				return nil, errors.New("无法核对已有网络的子网")
			}
			used = append(used, p)
		}
	}
	for _, family := range []string{"-4", "-6"} {
		if family == "-6" && !q.IPv6 {
			continue
		}
		raw, e := exec.CommandContext(ctx, "/usr/bin/ip", family, "route", "show").Output()
		routes, err := hostRoutes(string(raw))
		if e != nil || err != nil {
			return nil, errors.New("无法检查 NAS 路由，请确认对应的 IP 协议可用")
		}
		used = append(used, routes...)
	}
	return planBridge(q, used)
}

func hostRoutes(raw string) ([]netip.Prefix, error) {
	var routes []netip.Prefix
	for line := range strings.SplitSeq(raw, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if subnet.MatchString(f[0]) {
			f = f[1:]
		}
		if len(f) == 0 {
			return nil, ErrInvalid
		}
		if f[0] == "default" {
			continue
		}
		p, err := netip.ParsePrefix(f[0])
		if err != nil {
			addr, err := netip.ParseAddr(f[0])
			if err != nil {
				return nil, ErrInvalid
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p.Bits() != 0 {
			routes = append(routes, p)
		}
	}
	return routes, nil
}

func planBridge(q Request, used []netip.Prefix) ([]string, error) {
	for i, cidr := range []*string{&q.Network, &q.IPv6Subnet} {
		if i == 1 && !q.IPv6 {
			break
		}
		if *cidr != "" {
			p, err := netip.ParsePrefix(*cidr)
			if err != nil || slices.ContainsFunc(used, p.Overlaps) {
				return nil, errors.New("子网与 NAS 路由或已有网络重叠")
			}
			continue
		}
		for attempt := range 256 {
			var p netip.Prefix
			if i == 0 {
				p = netip.PrefixFrom(netip.AddrFrom4([4]byte{10, byte(207 + attempt), 81, 0}), 24)
			} else {
				a := [16]byte{0xfd}
				rand.Read(a[1:8])
				p = netip.PrefixFrom(netip.AddrFrom16(a), 64)
			}
			if !slices.ContainsFunc(used, p.Overlaps) {
				*cidr = p.String()
				break
			}
		}
		if *cidr == "" {
			return nil, errors.New("无法自动分配子网，请手动指定")
		}
	}
	return q.bridgeArgs()
}
