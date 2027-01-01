package main

import (
	"net"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

func TestPreflight(t *testing.T) {
	tcp, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer tcp.Close()
	udp, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer udp.Close()
	for _, binding := range []engine.Binding{
		{Protocol: "tcp", Loopback: true, HostPort: tcp.Addr().(*net.TCPAddr).Port, Port: 80},
		{Protocol: "udp", HostPort: udp.LocalAddr().(*net.UDPAddr).Port, Port: 53},
	} {
		m := &engine.Managed{Ports: []engine.Binding{binding}}
		plan := compose.Plan{Services: []compose.Service{{Name: "site", Request: engine.Request{Target: "demo", Managed: m}}}}
		s := engine.Snapshot{}
		if e := preflight("project", s, plan); e == nil || !strings.Contains(e.Error(), "占用") {
			t.Fatalf("%v %v", binding, e)
		}
		s.Containers = []engine.Container{{Names: []string{"demo"}, Owner: "another"}}
		if e := preflight("project", s, plan); e == nil || !strings.Contains(e.Error(), "容器名冲突") {
			t.Fatal(e)
		}
	}
}

func TestRejectedBeforePull(t *testing.T) {
	plan, err := compose.Compile(t.Context(), "demo", "0123456789abcdef01234567", compose.Files{YAML: "services: {web: {image: busybox, pids_limit: 42}}"})
	if err != nil {
		t.Fatal(err)
	}
	// A failed check must not need an engine call, even when a pull is requested.
	o := operation{ctx: t.Context()}
	e := o.prepare(engine.Snapshot{}, plan, &release{}, projectRequest{Pull: true})
	if e == nil || !strings.Contains(e.Error(), "pids_limit") {
		t.Fatal(e)
	}
}
