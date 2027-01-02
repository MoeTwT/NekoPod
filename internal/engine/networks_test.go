package engine

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestBridgeArgs(t *testing.T) {
	q := Request{Action: "network-create", Target: "extra", Network: "10.44.0.0/23", IPv6: true, IPv6Subnet: "fd12:3456::/64", IPv6Gateway: "fd12:3456::5"}
	args, e := q.Args()
	if e != nil || !slices.Equal(args, []string{"network", "create", "--driver", "bridge", "--ipv6", "--subnet", q.Network, "--gateway", "10.44.0.1", "--subnet", q.IPv6Subnet, "--gateway", q.IPv6Gateway, "extra"}) {
		t.Fatal(args, e)
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.Target = "none" }, func(r *Request) { r.Target = "podman" },
		func(r *Request) { r.Target = "--force" }, func(r *Request) { r.Target = "nekopod" },
		func(r *Request) { r.Network = "10.0.0.1/24" }, func(r *Request) { r.Network = "192.0.2.0/24" },
		func(r *Request) { r.Network = "10.0.0.0/31" }, func(r *Request) { r.Network = "10.0.0.0/8" },
		func(r *Request) { r.Gateway = "10.44.1.255" }, func(r *Request) { r.Gateway = "10.44.0.0" },
		func(r *Request) { r.Gateway = "10.42.0.1" }, func(r *Request) { r.IPv6 = false },
		func(r *Request) { r.IPv6Subnet = "" }, func(r *Request) { r.IPv6Subnet = "fd12:3456::/56" },
		func(r *Request) { r.IPv6Gateway = "fd12:3456::1%eth0" }, func(r *Request) { r.IPv6Gateway = "fd12:3456::" },
		func(r *Request) { r.IPv6Gateway = "fd12:3457::5" }, func(r *Request) { r.IPv6Subnet = "2001:db8::/64"; r.IPv6Gateway = "" },
	} {
		bad := q
		change(&bad)
		if _, err := bad.Args(); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestBridgeConflictAndAllocation(t *testing.T) {
	used, err := hostRoutes("default dev a\n10.207.81.4 dev b\nunreachable default dev c\nblackhole fd12:3::/48\nfd99::7 dev d\n")
	if err != nil || len(used) != 3 {
		t.Fatal(used, err)
	}
	q := Request{Action: "network-create", Target: "auto", IPv6: true}
	args, err := planBridge(q, used)
	if err != nil || !slices.Contains(args, "10.208.81.0/24") {
		t.Fatal(args, err)
	}
	p, err := netip.ParsePrefix(args[len(args)-2])
	if err != nil || !p.Addr().Is6() || !p.Addr().IsPrivate() || p.Bits() != 64 {
		t.Fatal(p, err)
	}
	q.IPv6Subnet = "fd12:3:0:1::/64"
	if _, err = planBridge(q, used); err == nil {
		t.Fatal("ignored IPv6 route")
	}
	q.IPv6Subnet = ""
	q.Network = "10.207.81.0/24"
	if _, err = planBridge(q, used); err == nil {
		t.Fatal("ignored single-host route")
	}
	if _, err := hostRoutes("local unknown"); err == nil {
		t.Fatal("malformed host route")
	}
}

func TestProtectedNetworks(t *testing.T) {
	raw := strings.ReplaceAll(`[
	{"name":"extra","id":"ID","driver":"bridge","ipv6_enabled":true},
	{"name":"nekopod","id":"ID","driver":"bridge"},
	{"name":"service","id":"ID","driver":"bridge","labels":{"io.nekopod.project-id":"00112233445566778899aabb"}},
	{"name":"alien","id":"ID","driver":"bridge","labels":{"other":"not-visible"}},
	{"name":"separate","id":"ID","driver":"bridge","internal":true},
	{"name":"vlan","id":"ID","driver":"macvlan"}]`, "ID", strings.Repeat("a", 64))
	nets, e := parseNetworks(raw)
	if e != nil || len(nets) != 6 || !nets[0].Editable || !nets[0].IPv6Enabled || nets[2].Owner == "" {
		t.Fatal(e, nets)
	}
	for _, n := range nets[1:] {
		if n.Editable {
			t.Fatal("unprotected network", n.Name)
		}
	}
	b, _ := json.Marshal(nets)
	if strings.Contains(string(b), "not-visible") {
		t.Fatal("leaked labels")
	}
}
