package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
)

func bridgeContainer(t *testing.T) containerInspect {
	c := sampleInspect(t)
	c.HostConfig.NetworkMode = "bridge"
	c.Config.CreateCommand[slices.Index(c.Config.CreateCommand, "--network")+1] = "nekopod"
	c.NetworkSettings.Networks = map[string]json.RawMessage{"nekopod": nil}
	return c
}

func TestNetworkMemberRestrictions(t *testing.T) {
	c := bridgeContainer(t)
	if m := memberOf(c, "extra"); m.Reason != "" || m.Connected {
		t.Fatal(m)
	}
	if _, e := c.source(); e != nil {
		t.Fatal(e)
	}
	c.NetworkSettings.Networks["extra"] = nil
	if m := memberOf(c, "extra"); m.Reason != "" || !m.Connected {
		t.Fatal(m)
	}
	if _, e := c.source(); e == nil || !strings.Contains(e.Error(), "附加网络") {
		t.Fatal("unsafe rebuild", e)
	}
	if m := memberOf(c, "nekopod"); m.Reason == "" {
		t.Fatal("primary network disconnect")
	}
	delete(c.NetworkSettings.Networks, "extra")
	if _, e := c.source(); e != nil {
		t.Fatal("edit not restored", e)
	}
	for _, change := range []func(*containerInspect){
		func(c *containerInspect) { c.Pod = "pod" },
		func(c *containerInspect) { c.IsInfra = true },
		func(c *containerInspect) { c.Config.Annotations = map[string]string{tcpproxy.Annotation: "hidden"} },
		func(c *containerInspect) { c.HostConfig.NetworkMode = "host" },
		func(c *containerInspect) { c.HostConfig.NetworkMode = "none" },
		func(c *containerInspect) { c.State.Status = "paused" },
		func(c *containerInspect) {
			c.Config.CreateCommand = []string{"podman", "run", c.Image, "--network", "nekopod"}
		},
		func(c *containerInspect) { c.NetworkSettings.Networks = map[string]json.RawMessage{"extra": nil} },
	} {
		c := bridgeContainer(t)
		change(&c)
		if m := memberOf(c, "extra"); m.Reason == "" {
			t.Fatal("unsafe member", m)
		}
	}
	n := engine.Network{Name: "extra", Driver: "bridge", Editable: true, IPv6Enabled: true}
	q := engine.Request{Network: n.Name, RuntimeProxy: engine.RuntimeProxy{Transparent: true}}
	if checkPrimaryNetwork([]engine.Network{n}, q) == nil {
		t.Fatal("transparent proxy on IPv6")
	}
	n.IPv6Enabled = false
	if e := checkPrimaryNetwork([]engine.Network{n}, q); e != nil {
		t.Fatal(e)
	}
	n.Editable = false
	if checkPrimaryNetwork([]engine.Network{n}, q) == nil {
		t.Fatal("unmanaged primary network")
	}
}

func TestNetworkBatch(t *testing.T) {
	n := engine.Network{Id: strings.Repeat("e", 64), Name: "extra", Editable: true}
	a, b := bridgeContainer(t), bridgeContainer(t)
	b.ID = strings.Repeat("c", 64)
	b.Config.Labels = map[string]string{"io.nekopod.project-id": strings.Repeat("d", 24)}
	ids := []string{a.ID, b.ID}
	var calls [][]string
	run := func(_ context.Context, args ...string) (string, error) {
		if slices.Equal(args, []string{"container", "inspect", a.ID, b.ID}) {
			raw, _ := json.Marshal([]containerInspect{a, b})
			return string(raw), nil
		}
		calls = append(calls, args)
		if len(calls) == 2 {
			return "", errors.New("private detail")
		}
		return "", nil
	}
	b.IsInfra = true
	if _, err := changeMembers(t.Context(), n, ids, false, run); err == nil || len(calls) != 0 {
		t.Fatal("partial mutation before validation")
	}
	b.IsInfra = false
	if _, err := changeMembers(t.Context(), n, ids, true, run); err == nil || len(calls) != 0 {
		t.Fatal("stale membership")
	}
	if _, err := changeMembers(t.Context(), n, ids, false, run); err == nil || !strings.Contains(err.Error(), "1/2") || strings.Contains(err.Error(), "private detail") {
		t.Fatal("unsafe batch error", err)
	}
	if len(calls) != 2 || !slices.Equal(calls[1], []string{"network", "connect", n.Id, b.ID}) {
		t.Fatal(calls)
	}
	for _, bad := range [][]string{nil, {a.ID, a.ID}, {"--all"}, {a.ID[:12]}} {
		q := projectRequest{Request: engine.Request{Action: "network-connect", Target: n.Name}, Revision: n.Id, Targets: bad}
		if _, e := networkAPI(t.Context(), q); e == nil || strings.Contains(e.Error(), "读取本机") {
			t.Fatal("missing input validation", bad)
		}
	}
}

func TestNetworkDeleteProtectsInUseName(t *testing.T) {
	t.Chdir(t.TempDir())
	id := strings.Repeat("a", 64)
	script := `#!/bin/sh
set -eu
case "$*" in
"network ls --format json") echo '[{"name":"extra","driver":"bridge","id":"` + id + `"}]' ;;
"network rm extra") echo checked > attempted; exit 1 ;;
*) echo unsafe > attempted; exit 1 ;;
esac
`
	if e := os.WriteFile("nekopod", []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	q := projectRequest{Request: engine.Request{Action: "network-rm", Target: "extra"}, Revision: strings.Repeat("b", 64)}
	if _, e := networkAPI(t.Context(), q); e == nil {
		t.Fatal("accepted recreated network")
	}
	if _, e := os.Stat("attempted"); !os.IsNotExist(e) {
		t.Fatal("stale network removed")
	}
	q.Revision = ""
	if _, e := networkAPI(t.Context(), q); e == nil || !strings.Contains(e.Error(), "刷新") {
		t.Fatal("missing revision must prompt refresh")
	}
	q.Revision = id
	if _, e := networkAPI(t.Context(), q); e == nil {
		t.Fatal("removed in-use network")
	}
	if b, _ := os.ReadFile("attempted"); string(b) != "checked\n" {
		t.Fatal("must use exact network name without force")
	}
}
