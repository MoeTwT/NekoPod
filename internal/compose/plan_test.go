package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

const testOwner = "0123456789abcdefabcdef12"
const example = `services:
  api:
    image: busybox:${TAG}
    environment:
      MESSAGE: ${MSG:-welcome}
    command: ["sh", "-c", "echo $$MESSAGE"]
    ports: ["127.0.0.1:38080:80"]
    depends_on: [db]
    volumes: ["store:/data:ro"]
  db:
    image: redis:7
volumes:
  store:
`

func TestPlan(t *testing.T) {
	t.Setenv("MSG", "host-secret")
	f := Files{YAML: example, EnvFile: "TAG=1.37.0", Override: "services:\n  api:\n    mem_limit: 64m\n    cpuset: '0-1'"}
	{
		p, e := Compile(context.Background(), "demo", testOwner, f)
		if e != nil {
			t.Fatal(e)
		}
		if len(p.Services) != 2 || p.Services[0].Name != "db" || p.Services[1].Image != "docker.io/library/busybox:1.37.0" {
			t.Fatal(p)
		}
		q := p.Services[1].Request
		if q.CPUSet != "0-1" || q.Memory != 64 || !q.Managed.Ports[0].Loopback || q.Managed.Ports[0].HostPort != 38080 || !q.Managed.Mounts[0].ReadOnly || q.Env[0] != "MESSAGE=welcome" || q.Command[2] != "echo $MESSAGE" {
			t.Fatal(q)
		}
	}
}
func TestDenied(t *testing.T) {
	for _, field := range []string{"build: .", "privileged: true", "env_file: /etc/passwd", "extends: {file: /tmp/a}", "volumes: ['/tmp:/data']", "network_mode: host", "devices: [/dev/null]", "cpus: -1", "pids_limit: -1", "cpuset: --privileged", "ports: ['1234:53/sctp']", "depends_on: [api]", "volumes: [v:/etc]", "restart: '--privileged'", "image: a"} {
		f := Files{YAML: "services:\n  api:\n    image: busybox\n    " + field + "\nvolumes:\n  v:"}
		if _, e := Compile(context.Background(), "demo", testOwner, f); e == nil {
			t.Error(field)
		}
	}
	for _, extra := range []string{"include: [/tmp/file]", "volumes: {store: {external: true}}", "services: {}\n---\nservices: {}", "services: {api: {ports: ['127.0.0.1:38080:81']}}"} {
		if _, e := Compile(context.Background(), "demo", testOwner, Files{YAML: strings.ReplaceAll(example, "${TAG}", "latest"), Override: extra}); e == nil {
			t.Error(extra)
		}
	}
}

func TestMultiplePorts(t *testing.T) {
	p, e := Compile(t.Context(), "dns", testOwner, Files{YAML: `services:
  server:
    image: busybox
    cpus: 0.5
    pids_limit: 128
    ports: ["127.0.0.1:1053:53/tcp","127.0.0.1:1053:53/udp","8080:80"]`})
	if e != nil {
		t.Fatal(e)
	}
	q := p.Services[0].Request
	q.Image = strings.Repeat("a", 64)
	a, e := q.Args()
	if e != nil || q.CPUMilli != 500 || q.PidsLimit != 128 {
		t.Fatal(e, q)
	}
	for _, address := range []string{"127.0.0.1:1053:53/tcp", "127.0.0.1:1053:53/udp", "0.0.0.0:8080:80/tcp"} {
		if !strings.Contains(strings.Join(a, " "), address) {
			t.Fatal(a)
		}
	}
}

func TestSharePlan(t *testing.T) {
	f := Files{YAML: `services:
  app:
    image: busybox
    volumes:
      - "/volume1/media:/mnt/input:ro"
      - type: bind
        source: /volume2/output
        target: /data
        bind:
          create_host_path: false
      - "cache:/config"
volumes:
  cache:
`}
	p, e := Compile(t.Context(), "demo", testOwner, f)
	if e != nil {
		t.Fatal(e)
	}
	mounts := p.Services[0].Request.Shares
	if len(p.Volumes) != 1 || !strings.HasSuffix(p.Volumes[0], "-cache") || len(mounts) != 2 || mounts[0].Writable || !mounts[1].Writable {
		t.Fatal(p, mounts)
	}
	for _, bad := range []string{"/etc:/mnt/input:ro", "/volume1/media:/config/overlap:ro", "/volume1/media:/mnt/input:Z", "/volume1/@appdata:/mnt/input:ro", "./dir:/mnt/input"} {
		f2 := Files{YAML: strings.Replace(f.YAML, "/volume1/media:/mnt/input:ro", bad, 1)}
		if _, e := Compile(t.Context(), "demo", testOwner, f2); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestNamedProjectWithDirectory(t *testing.T) {
	f := Files{Directory: "/volume2/Apps/player", YAML: `version: "3"
services:
  audio:
    image: deluan/navidrome:latest
    container_name: music-player
    user: "1001:100"
    ports: ["4533:4533"]
    restart: unless-stopped
    environment:
      ND_SCANSCHEDULE: "@every 1h"
      ND_ENABLESHARING: "true"
    volumes: ["./data:/data", "/volume1/Albums:/music:ro"]
`}
	p, e := Compile(t.Context(), "audio", testOwner, f)
	if e != nil {
		t.Fatal(e)
	}
	q := p.Services[0].Request
	q.Image = strings.Repeat("a", 64)
	args, e := q.Args()
	if e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{"--name music-player", "--user=1001:100", "--network-alias audio", "--restart=unless-stopped", "src=/volume2/Apps/player/data,dst=/data", "src=/volume1/Albums,dst=/music"} {
		if !strings.Contains(strings.Join(args, " "), want) {
			t.Fatal(want)
		}
	}
	if len(q.Managed.Relative) != 1 || q.Managed.Relative[0] != 0 || !q.Shares[0].Writable || q.Shares[1].Writable {
		t.Fatal(q.Shares)
	}
	for _, src := range []string{".", "./", "./config/cache"} {
		next := f
		next.YAML = strings.Replace(f.YAML, "./data", src, 1)
		if _, e := Compile(t.Context(), "audio", testOwner, next); e != nil {
			t.Fatal(src, e)
		}
	}
	for _, change := range [][2]string{{"./data", "../data"}, {"./data", "./a/../b"}, {"./data", "./.private"}, {"music-player", "--bad"}, {"1001:100", "-1"}, {"1001:100", "123:456:789"}} {
		next := f
		next.YAML = strings.Replace(f.YAML, change[0], change[1], 1)
		if _, e := Compile(t.Context(), "audio", testOwner, next); e == nil {
			t.Fatal(change)
		}
	}
	f.YAML += "  other: {image: busybox, container_name: music-player}\n"
	if _, e := Compile(t.Context(), "audio", testOwner, f); e == nil {
		t.Fatal("duplicate name")
	}
}

func TestRuntimeProxyOverrides(t *testing.T) {
	f := Files{RuntimeProxy: engine.RuntimeProxy{Endpoint: "http://proxy.example:8080", NoProxy: "db,.example.org"}, YAML: `services:
  app:
    image: busybox
  db:
    image: busybox
    x-nekopod-proxy: false
  web:
    image: busybox
    x-nekopod-proxy:
      url: socks5h://relay.example:1080
      no_proxy: app,db
`}
	p, e := Compile(t.Context(), "demo", testOwner, f)
	if e != nil {
		t.Fatal(e)
	}
	if p.Services[0].Request.RuntimeProxy != f.RuntimeProxy || p.Services[1].Request.RuntimeProxy != (engine.RuntimeProxy{}) || p.Services[2].Request.RuntimeProxy.Endpoint != "socks5h://relay.example:1080" || p.Services[2].Request.RuntimeProxy.NoProxy != "app,db" {
		t.Fatal("wrong effective proxy", p.Services)
	}
	f.Override = "services: {app: {x-nekopod-proxy: false}}"
	p, e = Compile(t.Context(), "demo", testOwner, f)
	if e != nil || p.Services[0].Request.RuntimeProxy.Endpoint != "" {
		t.Fatal("override failed", e)
	}
	f.Override = ""
	for _, v := range []string{"null", "true", "{}", "{url: false}", "{url: 'http://host:80', extra: true}", "{url: 'http://localhost:80'}", "{url: 'http://host:80', no_proxy: '*'}"} {
		next := f
		next.YAML = strings.Replace(f.YAML, "x-nekopod-proxy: false", "x-nekopod-proxy: "+v, 1)
		if _, e := Compile(t.Context(), "demo", testOwner, next); e == nil {
			t.Fatal("accepted", v)
		}
	}
	f.Override = "services: {app: {environment: {http_proxy: 'http://another.example:80'}}}"
	if _, e = Compile(t.Context(), "demo", testOwner, f); e == nil {
		t.Fatal("accepted conflicting environment")
	}
}

func TestTransparentOverride(t *testing.T) {
	f := Files{YAML: `services:
  app:
    image: busybox
    x-nekopod-proxy: {mode: transparent, url: "socks5://192.0.2.1:1080"}
  db:
    image: busybox
    x-nekopod-proxy: false
`}
	p, e := Compile(t.Context(), "demo", testOwner, f)
	if e != nil || !p.Services[0].Request.RuntimeProxy.Transparent || p.Services[1].Request.RuntimeProxy.Transparent {
		t.Fatal(e)
	}
	f.YAML = strings.Replace(f.YAML, "transparent", "unknown", 1)
	if _, e := Compile(t.Context(), "demo", testOwner, f); e == nil {
		t.Fatal("accepted unknown mode")
	}
}
