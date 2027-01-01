package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

func TestModeIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx := context.Background()
	for _, q := range []engine.Request{
		{Mode: "remote", Action: "status"}, {Mode: "native", Action: "vm-start"},
		{Mode: "enhanced", Action: "vm-start"}, {Mode: "enhanced", Action: "start", Target: strings.Repeat("a", 64)},
		{Mode: "enhanced", Action: "exec"}, {Mode: "enhanced", Action: "pod-create", Target: "x", Network: "nekopod", HostPort: 8080, Port: 80},
	} {
		if _, err := dispatch(ctx, q); err == nil {
			t.Fatal(q)
		}
	}
	v, err := dispatch(ctx, engine.Request{Mode: "enhanced", Action: "status"})
	b, _ := json.Marshal(v)
	if err != nil || !strings.Contains(string(b), `"Installed":false`) || strings.Contains(string(b), "Containers") {
		t.Fatal(string(b), err)
	}
}
func TestVMIntegration(t *testing.T) {
	dir := os.Getenv("NEKOPOD_KVM_LAB")
	if dir == "" {
		t.Skip("dedicated KVM lab required")
	}
	t.Chdir(dir)
	if _, e := os.Stat("lab-only"); e != nil {
		t.Fatal(e)
	}
	run := func(q engine.Request) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		q.Mode = "enhanced"
		v, e := dispatch(ctx, q)
		if e != nil {
			t.Fatal(q.Action, e)
		}
		b, _ := json.Marshal(v)
		t.Log(q.Action, string(b[:min(240, len(b))]))
		return string(b)
	}
	defer func() { run(engine.Request{Action: "vm-stop"}) }()
	run(engine.Request{Action: "vm-start"})
	status := run(engine.Request{Action: "status"})
	if !strings.Contains(status, `"SeccompEnabled":true`) || !strings.Contains(status, `"CgroupVersion":"v2"`) {
		t.Fatal(status)
	}
	run(engine.Request{Action: "volume-create", Target: "np-lab"})
	run(engine.Request{Action: "vm-stop"})
	run(engine.Request{Action: "vm-start"})
	if !strings.Contains(run(engine.Request{Action: "status"}), "np-lab") {
		t.Fatal("lost volume")
	}
	if proxy := os.Getenv("NEKOPOD_LAB_PROXY"); proxy != "" {
		var img, containerID string
		if err := json.Unmarshal([]byte(run(engine.Request{Action: "pull", Image: "docker.io/library/busybox:1.37.0", Proxy: proxy})), &img); err != nil {
			t.Fatal(err)
		}
		cmd := []string{"sh", "-c", "cat /sys/fs/cgroup/cpu.max /sys/fs/cgroup/pids.max /sys/fs/cgroup/memory.max; grep Seccomp: /proc/self/status; [ -f /data/check ] || echo kept >/data/check; exec httpd -f -p 8080 -h /data"}
		if err := json.Unmarshal([]byte(run(engine.Request{Action: "create", Image: strings.TrimPrefix(img, "sha256:"), Network: "nekopod", Target: "np-check", HostPort: 39377, Port: 8080, Loopback: true, CPUMilli: 500, PidsLimit: 64, Memory: 64, Command: cmd, Volume: "np-lab", Mount: "/data"})), &containerID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		logs := run(engine.Request{Action: "logs", Target: containerID})
		if !strings.Contains(logs, "50000 100000") || !strings.Contains(logs, `64\n67108864`) || !strings.Contains(logs, `Seccomp:\t2`) {
			t.Fatal(logs)
		}
		checkHTTP := func() {
			t.Helper()
			client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
			defer client.CloseIdleConnections()
			r, e := client.Get("http://127.0.0.1:39377/check")
			if e != nil {
				t.Fatal(e)
			}
			defer r.Body.Close()
			b, _ := io.ReadAll(io.LimitReader(r.Body, 20))
			if string(b) != "kept\n" {
				t.Fatal(string(b))
			}
			t.Log("forwarding and volume contents OK")
		}
		checkHTTP()
		if e := vmLifecycle(context.Background(), true); e != nil {
			t.Fatal(e)
		}
		if e := vmLifecycle(context.Background(), false); e != nil {
			t.Fatal(e)
		}
		time.Sleep(time.Second)
		checkHTTP()
		run(engine.Request{Action: "stop", Target: containerID})
		run(engine.Request{Action: "rm", Target: containerID})
		l, e := net.Listen("tcp4", "127.0.0.1:39377")
		if e != nil {
			t.Fatal("port still busy", e)
		}
		l.Close()
		run(engine.Request{Action: "rmi", Target: strings.TrimPrefix(img, "sha256:")})
	}
	run(engine.Request{Action: "volume-rm", Target: "np-lab"})
}

func TestForwardingRules(t *testing.T) {
	m := mapping{Port: 1024, Loopback: true}
	if r, e := m.rule(true); e != nil || r != "hostfwd_add nat tcp:127.0.0.1:1024-10.0.2.15:1024" {
		t.Fatal(r, e)
	}
	m.Loopback = false
	if r, e := m.rule(false); e != nil || r != "hostfwd_remove nat tcp:0.0.0.0:1024" {
		t.Fatal(r, e)
	}
	for _, port := range []int{-1, 0, 80, 1023, 65536} {
		if _, err := (mapping{Port: port}).rule(true); err == nil {
			t.Fatal(port)
		}
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0700); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("1", 64)
	p := portSet{id: m}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	if got, e := readPorts(); e != nil || got[id] != m {
		t.Fatal(got, e)
	}
	p[strings.Repeat("2", 64)] = m
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	if _, e := readPorts(); e == nil {
		t.Fatal("accepted duplicate host port")
	}
}
func TestExistingDiskNotFormatted(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(diskPath, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := boot(context.Background(), vmInfo{KVM: true, Installed: true}); e == nil {
		t.Fatal("accepted broken disk")
	}
	if raw, err := os.ReadFile(diskPath); err != nil || string(raw) != "keep" {
		t.Fatal(err)
	}
}
