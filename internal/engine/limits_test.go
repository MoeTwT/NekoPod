package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNativeLimits(t *testing.T) {
	dir := t.TempDir()
	makeFile := func(name, value string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	makeFile("cpuset/cpuset.cpus", "0-7")
	makeFile("status", "Name: helper\nCpus_allowed_list:\t0-3,6\n")
	status := filepath.Join(dir, "status")
	l := detectLimits(dir, status)
	if l.Pids || l.Quota || l.CPUs != "0-3,6" || l.Check(Request{CPUSet: "0,2-3,6"}) != nil {
		t.Fatal(l)
	}
	for _, q := range []Request{{CPUSet: "0-7"}, {CPUSet: "2-1"}, {CPUSet: "0-2,2"}, {CPUSet: "-1"}, {CPUMilli: 100}, {PidsLimit: 32}} {
		if l.Check(q) == nil {
			t.Fatal("accepted", q)
		}
	}
	makeFile("cpu,cpuacct/cpu.cfs_quota_us", "-1")
	makeFile("cpu,cpuacct/cpu.cfs_period_us", "100000")
	makeFile("pids/pids.current", "44")
	l = detectLimits(dir, status)
	q := Request{Action: "create", Target: "api", Image: strings.Repeat("a", 64), Network: "nekopod", CPUMilli: 500, PidsLimit: 32, CPUSet: "1-2"}
	args, e := q.Args()
	if e != nil || l.Check(q) != nil || !slices.Contains(args, "--cpus=0.500") || !slices.Contains(args, "--pids-limit=32") || !slices.Contains(args, "--cpuset-cpus=1-2") {
		t.Fatal(args, l, e)
	}
	for _, bad := range []Request{{CPUMilli: -1}, {CPUMilli: 1}, {PidsLimit: -1}, {CPUSet: "1,1"}} {
		bad.Action, bad.Target, bad.Network, bad.Image = q.Action, q.Target, q.Network, q.Image
		if _, e := bad.Args(); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestActivityFiltersInfraAndLabels(t *testing.T) {
	rows, e := parseContainers(`[{"IsInfra":true},{"Id":"sample","Names":["web"],"Labels":{"io.nekopod.project-id":"0123456789abcdef01234567","com.docker.compose.service":"app","unrelated":"ignored"}}]`)
	if e != nil || len(rows) != 1 || rows[0].Service != "app" || rows[0].Owner != "0123456789abcdef01234567" {
		t.Fatal(e, rows)
	}
	if _, e = parseContainers("invalid"); e == nil {
		t.Fatal("invalid snapshot")
	}
}
