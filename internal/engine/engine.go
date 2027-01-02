// Package engine defines the sole interface between the DSM app and root.
package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
)

const Socket = "/run/nekopod/control.sock"
const MaxBody = 256 << 10

type Request struct {
	RuntimeProxy                                              RuntimeProxy `json:",omitzero"`
	Shares                                                    []ShareMount `json:",omitempty"`
	CPUMilli, PidsLimit                                       int
	Managed                                                   *Managed `json:",omitempty"`
	CPUSet                                                    string
	Action, Target, Image, Network, Proxy, Volume, Mount, Pod string
	HostPort, Port, Memory, CPUShares                         int
	Command, Env                                              []string
	ReadOnly, Loopback                                        bool
}

var (
	cpuSet     = regexp.MustCompile(`^[0-9]{1,4}(-[0-9]{1,4})?(,[0-9]{1,4}(-[0-9]{1,4})?)*$`)
	name       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)
	id         = regexp.MustCompile(`^[0-9a-f]{64}$`)
	image      = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?(/[a-z0-9][a-z0-9._-]*)+(:[a-zA-Z0-9_.-]+|@sha256:[a-f0-9]{64})?$`)
	mount      = regexp.MustCompile(`^/(data|mnt|opt|config|app|srv|var/lib|music|media)(/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*)*$`)
	env        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	subnet     = regexp.MustCompile(`^(?:local|unreachable|blackhole|prohibit|broadcast|throw)$`)
	ErrInvalid = errors.New("invalid parameter or unsupported operation")
)

func PickSubnet(in io.Reader) (string, error) {
	var used []netip.Prefix
	s := bufio.NewScanner(in)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 || fields[0] == "default" {
			continue
		}
		i := 0
		if subnet.MatchString(fields[0]) {
			i++
		}
		if len(fields) <= i {
			return "", ErrInvalid
		}
		addr := fields[i]
		if !strings.Contains(addr, "/") {
			addr += "/32"
		}
		p, e := netip.ParsePrefix(addr)
		if e != nil {
			return "", fmt.Errorf("invalid route %s", addr)
		}
		used = append(used, p)
	}
	if s.Err() != nil {
		return "", s.Err()
	}
	if len(used) == 0 {
		return "", errors.New("no usable route table")
	}
candidates:
	for n := 0; n < 256; n++ {
		p := netip.PrefixFrom(netip.AddrFrom4([4]byte{10, byte((207 + n) % 256), 81, 0}), 24)
		for _, u := range used {
			if p.Overlaps(u) {
				continue candidates
			}
		}
		return p.String(), nil
	}
	return "", errors.New("no unused subnet")
}
func ProxyEnv(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.Port() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || len(raw) > 1024 {
		return nil, ErrInvalid
	}
	port, e := strconv.ParseUint(u.Port(), 10, 16)
	if e != nil || port == 0 {
		return nil, ErrInvalid
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, ErrInvalid
	}
	return []string{"HTTPS_PROXY=" + raw, "HTTP_PROXY=" + raw}, nil
}
func (q Request) Args() ([]string, error) {
	t := q.Target
	switch q.Action {
	case "start", "stop", "restart", "pause", "unpause", "rm", "rmi", "logs", "stats":
		if !id.MatchString(t) {
			return nil, ErrInvalid
		}
		if q.Action == "logs" {
			return []string{"logs", "--tail", "250", t}, nil
		}
		if q.Action == "stats" {
			return []string{"stats", "--no-stream", "--format", "json", t}, nil
		}
		return []string{q.Action, t}, nil
	case "pull":
		if len(q.Image) > 256 || !image.MatchString(q.Image) || !strings.ContainsAny(strings.Split(q.Image, "/")[0], ".:") {
			return nil, ErrInvalid
		}
		if _, e := ProxyEnv(q.Proxy); e != nil {
			return nil, e
		}
		return []string{"pull", "--quiet", "--retry=1", "--tls-verify=true", "docker://" + q.Image}, nil
	case "pod-start", "pod-stop", "pod-rm":
		if !id.MatchString(t) {
			return nil, ErrInvalid
		}
		return append(strings.Split(q.Action, "-"), t), nil
	case "network-create", "volume-create", "volume-rm", "pod-create", "network-rm":
		if !name.MatchString(t) || t == "nekopod" {
			return nil, ErrInvalid
		}
		if q.Managed != nil && (q.Action == "network-create" || q.Action == "volume-create") {
			a, e := q.Managed.args(strings.Split(q.Action, "-"))
			return append(a, t), e
		}
		if q.Action == "network-create" {
			p, e := netip.ParsePrefix(q.Network)
			if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() != 24 || p != p.Masked() {
				return nil, ErrInvalid
			}
			return []string{"network", "create", "--subnet", p.String(), t}, nil
		}
		if q.Action == "pod-create" {
			// Podman 5.8 only propagates --share-parent=false when an infra container exists.
			return q.networkArgs([]string{"pod", "create", "--name", t, "--infra=true", "--share-parent=false", "--security-opt=no-new-privileges", "--label", podLabel + "=1"})
		}
		return append(strings.Split(q.Action, "-"), t), nil
	case "create":
		if !name.MatchString(t) || !id.MatchString(q.Image) {
			return nil, ErrInvalid
		}
		a := []string{"run", "-d", "--pull=never", "--security-opt=no-new-privileges", "--http-proxy=false", "--name", t}
		if q.Managed != nil {
			if q.Managed.Service == "" || q.Pod != "" {
				return nil, ErrInvalid
			}
			var e error
			a, e = q.Managed.args(append([]string{"create", "--image-volume=ignore"}, a[2:]...))
			if e != nil {
				return nil, e
			}
		}
		if q.Pod != "" {
			if !id.MatchString(q.Pod) || q.Network != "" || q.Port != 0 || q.HostPort != 0 {
				return nil, ErrInvalid
			}
			a = append(a, "--pod", q.Pod)
		} else {
			var err error
			a, err = q.networkArgs(a)
			if err != nil {
				return nil, err
			}
		}
		if q.CPUMilli != 0 {
			if q.CPUMilli < 10 || q.CPUMilli > 1024000 {
				return nil, ErrInvalid
			}
			a = append(a, fmt.Sprintf("--cpus=%.3f", float64(q.CPUMilli)/1000))
		}
		if q.PidsLimit != 0 {
			if q.PidsLimit < 1 || q.PidsLimit > 4194304 {
				return nil, ErrInvalid
			}
			a = append(a, fmt.Sprintf("--pids-limit=%d", q.PidsLimit))
		}
		if q.CPUSet != "" {
			if _, e := cpuList(q.CPUSet); len(q.CPUSet) > 128 || e != nil {
				return nil, ErrInvalid
			}
			a = append(a, "--cpuset-cpus="+q.CPUSet)
		}
		if q.Memory != 0 {
			if q.Memory < 8 || q.Memory > 1048576 {
				return nil, ErrInvalid
			}
			a = append(a, fmt.Sprintf("--memory=%dm", q.Memory))
		}
		if q.CPUShares != 0 {
			if q.CPUShares < 2 || q.CPUShares > 262144 {
				return nil, ErrInvalid
			}
			a = append(a, fmt.Sprintf("--cpu-shares=%d", q.CPUShares))
		}
		if q.Volume != "" || q.Mount != "" {
			if !name.MatchString(q.Volume) || !mount.MatchString(q.Mount) {
				return nil, ErrInvalid
			}
			v := q.Volume + ":" + q.Mount
			if q.ReadOnly {
				v += ":ro"
			}
			a = append(a, "-v", v)
		}
		a, err := q.shareArgs(a)
		if err != nil {
			return nil, err
		}
		for _, v := range q.Env {
			if !env.MatchString(v) {
				return nil, ErrInvalid
			}
			a = append(a, "--env", v)
		}
		a, err = q.runtimeArgs(a)
		if err != nil {
			return nil, err
		}
		return append(append(a, q.Image), q.Command...), nil
	}
	return nil, ErrInvalid
}

// Keep output bounded even when log lines are very long.
type limitBuffer struct {
	buffer bytes.Buffer
	Max    int
}

func (b *limitBuffer) String() string { return b.buffer.String() }
func (b *limitBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if left := b.Max - b.buffer.Len(); left > 0 {
		b.buffer.Write(p[:min(left, n)])
	}
	return n, nil
}
func Run(ctx context.Context, extra []string, args ...string) (string, error) {
	return run(ctx, extra, nil, args...)
}
func run(ctx context.Context, extra []string, files []*os.File, args ...string) (string, error) {
	if len(args) >= 2 && (args[0] == "start" || args[0] == "restart") && !tcpproxy.Installed() {
		// A damaged installation must not silently start a proxied workload
		// directly. Unannotated containers can still be recovered independently.
		var annotations map[string]string
		raw, err := Run(ctx, nil, "container", "inspect", "--format", "{{json .Config.Annotations}}", args[1])
		if err != nil || json.Unmarshal([]byte(raw), &annotations) != nil || annotations[tcpproxy.Annotation] != "" {
			return "", errors.New("无法确认透明代理启动配置，请重启 NekoPod 管理服务")
		}
	}
	if len(args) > 0 && (args[0] == "create" || args[0] == "run") {
		for i, arg := range args {
			if i > 0 && args[i-1] == "--annotation" && strings.HasPrefix(arg, tcpproxy.Annotation+"=") && !tcpproxy.Installed() {
				return "", errors.New("本机管理服务未配置透明代理")
			}
		}
	}
	cmd := exec.CommandContext(ctx, "./nekopod", args...)
	cmd.ExtraFiles = files
	cmd.Env = append([]string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C"}, extra...)
	out := &limitBuffer{Max: 4 << 20}
	errout := &limitBuffer{Max: 8192}
	cmd.Stdout = out
	cmd.Stderr = errout
	var e error
	report, _ := ctx.Value(progressKey{}).(func(TransferProgress))
	if report != nil && len(args) > 0 && (args[0] == "pull" || args[0] == "push") {
		e = runProgress(cmd, report)
	} else {
		e = cmd.Run()
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if e != nil {
		if _, safe := e.(transferError); len(extra) > 0 && !safe {
			return "", errors.New("proxy request failed; check the proxy and registry")
		}
		if msg := strings.TrimSpace(errout.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", e
	}
	return strings.TrimSpace(out.String()), nil
}

type Container struct {
	Owner, Service                             string
	Id, Image, ImageID, State, Status, PodName string
	IsInfra                                    bool
	Names, Networks                            []string
	Ports                                      []struct {
		HostIP        string `json:"host_ip"`
		HostPort      int    `json:"host_port"`
		ContainerPort int    `json:"container_port"`
		Protocol      string `json:"protocol"`
	}
}
type Image struct {
	Id               string
	Names            []string
	Size, Containers int64
}
type Volume struct{ Name, Driver, Owner string }
type Network struct {
	Owner        string
	Name, Driver string
	Subnets      []struct{ Subnet, Gateway string }
}

type Snapshot struct {
	FolderBrowser    bool
	ContainerDetails bool
	TransparentProxy bool
	RuntimeProxy     bool
	RegistryAuth     bool
	PrivateCatalog   bool
	RegistryCA       bool
	RegistryPush     bool
	ProjectDirectory bool
	RegistrySearch   bool
	Rebuild          bool
	ShareMounts      bool
	ProxyProfiles    bool
	Limits           Limits
	ImagePorts       bool
	Compose          bool
	PodCreation      bool
	PodMembers       bool
	Containers       []Container
	Images           []Image
	Volumes          []Volume
	Networks         []Network
	Pods             []Pod
	Info             struct {
		Version struct{ Version string }
		Host    struct {
			Kernel, Arch, CgroupVersion, NetworkBackend string
			MemTotal, MemFree                           uint64
			Security                                    struct{ SeccompEnabled, ApparmorEnabled bool }
		}
		Store struct {
			GraphDriverName                   string
			GraphRootAllocated, GraphRootUsed uint64
		}
	}
}

// Activity only asks Podman for the volatile container list. Keep the
// filtering and label handling identical to the full snapshot.
func Activity(ctx context.Context) ([]Container, error) {
	raw, e := Run(ctx, nil, "ps", "-a", "--pod", "--format", "json")
	if e != nil {
		return nil, e
	}
	return parseContainers(raw)
}
func parseContainers(raw string) ([]Container, error) {
	var rows []Container
	if e := json.Unmarshal([]byte(raw), &rows); e != nil {
		return nil, e
	}
	if e := projectLabels(raw, func(i int, id, service string) { rows[i].Owner = id; rows[i].Service = service }); e != nil {
		return nil, e
	}
	visible := make([]Container, 0, len(rows))
	for _, c := range rows {
		if !c.IsInfra {
			visible = append(visible, c)
		}
	}
	return visible, nil
}

// Podman can return one row per tag with the same ID and Names.
func uniqueImages(rows []Image) []Image {
	indices := make(map[string]int, len(rows))
	result := rows[:0]
	for _, row := range rows {
		if i, ok := indices[row.Id]; ok && row.Id != "" {
			for _, name := range row.Names {
				if !slices.Contains(result[i].Names, name) {
					result[i].Names = append(result[i].Names, name)
				}
			}
			continue
		}
		indices[row.Id] = len(result)
		result = append(result, row)
	}
	return result
}
func Status(ctx context.Context) (Snapshot, error) {
	var s Snapshot
	s.ImagePorts = true
	s.Compose = true
	s.Rebuild = true
	s.RegistrySearch = true
	s.RegistryAuth = true
	s.PrivateCatalog = true
	s.RegistryCA = true
	s.RegistryPush = true
	s.RuntimeProxy = true
	s.FolderBrowser = true
	s.ContainerDetails = true
	s.TransparentProxy = tcpproxy.Installed()
	s.ProjectDirectory = true
	s.ShareMounts = true
	s.ProxyProfiles = true
	s.Limits = DetectLimits()
	s.PodCreation, s.PodMembers = true, true
	queries := []struct {
		cmd string
		dst any
	}{{"ps -a --pod", &s.Containers}, {"images", &s.Images}, {"volume ls", &s.Volumes}, {"network ls", &s.Networks}, {"pod ps", &s.Pods}, {"info", &s.Info}}
	var wg sync.WaitGroup
	errs := make([]error, len(queries))
	for i, q := range queries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, e := Run(ctx, nil, append(strings.Fields(q.cmd), "--format", "json")...)
			if e == nil {
				if q.cmd == "ps -a --pod" {
					s.Containers, e = parseContainers(raw)
				} else if q.cmd == "pod ps" {
					s.Pods, e = parsePods(raw)
				} else {
					e = json.Unmarshal([]byte(raw), q.dst)
					if e == nil {
						switch q.cmd {
						case "images":
							s.Images = uniqueImages(s.Images)
						case "network ls":
							e = projectLabels(raw, func(i int, id, _ string) { s.Networks[i].Owner = id })
						case "volume ls":
							e = projectLabels(raw, func(i int, id, _ string) { s.Volumes[i].Owner = id })
						}
					}
				}
			}
			if e != nil {
				errs[i] = fmt.Errorf("%s: %w", q.cmd, e)
			}
		}()
	}
	wg.Wait()
	return s, errors.Join(errs...)
}
func Audit(action, target string, ok bool) {
	if !name.MatchString(target) {
		target = "-"
	}
	if !name.MatchString(action) {
		action = "-"
	}
	fmt.Fprintf(os.Stderr, "action=%s target=%s ok=%t\n", action, target, ok)
}

// CheckSubnet rejects conflicts with active DSM routes and inactive NekoPod networks.
func CheckSubnet(ctx context.Context, requested string) error {
	prefix, err := netip.ParsePrefix(requested)
	if err != nil {
		return err
	}
	routes, err := exec.CommandContext(ctx, "/usr/bin/ip", "-4", "route", "show").Output()
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(routes), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] == "default" {
			continue
		}
		i := 0
		if subnet.MatchString(f[0]) {
			i++
		}
		if i >= len(f) {
			return ErrInvalid
		}
		addr := f[i]
		if !strings.Contains(addr, "/") {
			addr += "/32"
		}
		route, e := netip.ParsePrefix(addr)
		if e != nil || route.Overlaps(prefix) {
			return errors.New("subnet conflicts with host routes")
		}
	}
	raw, e := Run(ctx, nil, "network", "ls", "--format", "json")
	if e != nil {
		return e
	}
	var nets []Network
	if e = json.Unmarshal([]byte(raw), &nets); e != nil {
		return e
	}
	for _, n := range nets {
		for _, s := range n.Subnets {
			p, e := netip.ParsePrefix(s.Subnet)
			if e != nil || p.Overlaps(prefix) {
				return errors.New("subnet conflicts with a Podman network")
			}
		}
	}
	return nil
}
