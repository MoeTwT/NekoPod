// Package compose translates an in-memory Compose project into typed engine
// requests. No compose executable, host environment or working tree is used.
package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"

	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/compose-spec/compose-go/v2/dotenv"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

var Name = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,31}$")
var key = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,39}$")

type Files struct {
	RuntimeProxy            engine.RuntimeProxy `json:",omitzero"`
	YAML, Override, EnvFile string
	Directory               string `json:",omitempty"`
}
type Service struct {
	Name, Image string
	Depends     []string
	Request     engine.Request
}
type Plan struct {
	Services []Service
	Volumes  []string
	Network  string
}

func (f Files) CheckSize() error {
	if e := f.RuntimeProxy.Validate(); e != nil {
		return e
	}
	if f.Directory != "" && !engine.SharePath(f.Directory) {
		return errors.New("请选择已授权的 NAS 项目目录")
	}
	if len(f.YAML)+len(f.Override)+len(f.EnvFile) > 128<<10 {
		return errors.New("项目文件总计不能超过 128 KiB")
	}
	return nil
}

func fields(v any, path, allowed string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok && v != nil {
		return nil, fmt.Errorf("%s 应为映射", path)
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(strings.Fields(allowed), k) {
			return nil, fmt.Errorf("暂不支持 %s.%s", path, k)
		}
	}
	return m, nil
}

// Inspect exactly the map passed to the loader, after YAML merges. Reject
// file-reading fields before Compose can resolve or normalize any of them.
func parse(filename, text string) (types.ConfigFile, error) {
	var root map[string]any
	d := yaml.NewDecoder(strings.NewReader(text))
	if err := d.Decode(&root); err != nil {
		return types.ConfigFile{}, fmt.Errorf("%s 解析失败: %w", filename, err)
	}
	cf := types.ConfigFile{Filename: filename, Config: root}
	if root == nil || d.Decode(new(any)) != io.EOF {
		return cf, errors.New("每个文件仅支持一个非空 YAML 文档")
	}
	if _, e := fields(root, "compose", "version name services volumes networks"); e != nil {
		return cf, e
	}
	delete(root, "version")
	for _, kind := range []string{"services", "volumes", "networks"} {
		if root[kind] == nil {
			continue
		}
		entries, ok := root[kind].(map[string]any)
		if !ok || len(entries) > 32 {
			return cf, fmt.Errorf("%s 应为最多 32 项的映射", kind)
		}
		for k, v := range entries {
			if !key.MatchString(k) {
				return cf, fmt.Errorf("%s 名称无效或超过 40 个字符", kind)
			}
			allowed := ""
			if kind == "services" {
				allowed = "image x-nekopod-proxy container_name user command entrypoint environment ports volumes depends_on restart read_only mem_limit cpu_shares cpuset cpus pids_limit"
			}
			if kind == "networks" && k != "default" {
				return cf, errors.New("仅支持项目独立的 default 网络")
			}
			if _, e := fields(v, kind+"."+k, allowed); e != nil {
				return cf, e
			}
		}
	}
	return cf, nil
}

func Compile(ctx context.Context, name, owner string, f Files) (plan Plan, err error) {
	if len(owner) != 24 || !Name.MatchString(name) {
		return plan, engine.ErrInvalid
	}
	if e := f.CheckSize(); e != nil {
		return plan, e
	}
	env, e := dotenv.UnmarshalWithLookup(f.EnvFile, func(string) (string, bool) { return "", false })
	if e != nil {
		return plan, errors.New(".env 格式错误，请检查变量名和引号")
	}
	cfg := types.ConfigDetails{WorkingDir: "/project", Environment: env}
	for _, x := range []struct{ path, body string }{{"compose.yaml", f.YAML}, {"compose.override.yaml", f.Override}} {
		if x.path != "compose.yaml" && strings.TrimSpace(x.body) == "" {
			continue
		}
		cf, e := parse(x.path, x.body)
		if e != nil {
			return plan, e
		}
		cfg.ConfigFiles = append(cfg.ConfigFiles, cf)
	}
	p, e := loader.LoadWithContext(ctx, cfg, func(o *loader.Options) {
		o.SetProjectName(name, true)
		o.SkipExtends = true
		o.SkipInclude = true
		o.ResolvePaths = false
		o.SkipResolveLabels = true
		o.SkipResolveEnvironment = true
	})
	if e != nil {
		return plan, e
	}
	if len(p.Services) < 1 || len(p.Services) > 16 {
		return plan, errors.New("项目需要 1 至 16 个服务")
	}
	prefix := "np-" + name + "-" + owner[:10] + "-"
	plan.Network = prefix + "default"
	used := map[string]bool{}
	containers := map[string]bool{}
	done := map[string]bool{}
	var visit func(string) error
	visit = func(n string) error {
		if ok, seen := done[n]; seen {
			if !ok {
				return errors.New("depends_on 存在循环依赖")
			}
			return nil
		}
		done[n] = false
		s, exists := p.Services[n]
		if !exists {
			return fmt.Errorf("缺少服务 %s", n)
		}
		deps := slices.Sorted(maps.Keys(s.DependsOn))
		for _, dep := range deps {
			d := s.DependsOn[dep]
			if d.Condition != "service_started" || d.Restart || !d.Required {
				return fmt.Errorf("%s 仅支持必需的 service_started 依赖", n)
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		ref, e := reference.ParseNormalizedNamed(s.Image)
		if e != nil {
			return fmt.Errorf("%s 镜像引用无效", n)
		}
		img := reference.TagNameOnly(ref).String()
		if _, e = (engine.Request{Action: "pull", Image: img}).Args(); e != nil {
			return fmt.Errorf("%s 镜像地址不受支持", n)
		}
		if s.MemLimit%(1<<20) != 0 {
			return fmt.Errorf("%s 内存需为整 MiB", n)
		}
		milli := math.Round(float64(s.CPUS) * 1000)
		if s.CPUS < 0 || s.CPUS > 1024 || float32(milli/1000) != s.CPUS {
			return fmt.Errorf("%s 的 cpus 需为正数且最多三位小数", n)
		}
		m := &engine.Managed{ProjectDir: f.Directory, User: s.User, Owner: owner, Project: name, Service: n, Restart: s.Restart, Entrypoint: s.Entrypoint, ReadOnly: s.ReadOnly}
		q := engine.Request{Action: "create", Target: prefix + n, Network: plan.Network, Managed: m, Command: s.Command, Memory: int(s.MemLimit >> 20), CPUShares: int(s.CPUShares), CPUSet: s.CPUSet, CPUMilli: int(milli), PidsLimit: int(s.PidsLimit)}
		q.RuntimeProxy = f.RuntimeProxy
		if value, ok := s.Extensions["x-nekopod-proxy"]; ok {
			q.RuntimeProxy, e = serviceProxy(value)
			if e != nil {
				return fmt.Errorf("%s: %w", n, e)
			}
		}
		if s.ContainerName != "" {
			if !key.MatchString(s.ContainerName) {
				return fmt.Errorf("%s 的 container_name 需以字母或数字开头，限 40 位，可含点、短横线和下划线", n)
			}
			q.Target = s.ContainerName
		}
		if containers[q.Target] {
			return fmt.Errorf("项目内容器名重复：%s", q.Target)
		}
		containers[q.Target] = true
		if s.Command != nil && len(s.Command) == 0 {
			return fmt.Errorf("%s 暂不支持清空镜像命令", n)
		}
		for _, k := range slices.Sorted(maps.Keys(s.Environment)) {
			v := s.Environment[k]
			if v == nil {
				val, found := env[k]
				if !found {
					return fmt.Errorf("%s 的环境变量 %s 未在 .env 定义", n, k)
				}
				v = &val
			}
			q.Env = append(q.Env, k+"="+*v)
		}
		if len(s.Ports) > 16 {
			return fmt.Errorf("%s 每个服务最多支持 16 个端口映射", n)
		}
		for _, port := range s.Ports {
			h, e := strconv.Atoi(port.Published)
			if e != nil || h < 1024 || h > 65535 || port.Target < 1 || port.Target > 65535 || (port.Protocol != "tcp" && port.Protocol != "udp") || !slices.Contains([]string{"", "127.0.0.1", "0.0.0.0"}, port.HostIP) {
				return fmt.Errorf("%s 需要固定 TCP 或 UDP 端口，宿主端口为 1024–65535，地址为 127.0.0.1 或 0.0.0.0", n)
			}
			key := fmt.Sprintf("%d/%s", h, port.Protocol)
			if used[key] {
				return fmt.Errorf("项目内重复使用端口 %s", key)
			}
			used[key] = true
			m.Ports = append(m.Ports, engine.Binding{HostPort: h, Port: int(port.Target), Loopback: port.HostIP == "127.0.0.1", Protocol: port.Protocol})
		}
		for _, v := range s.Volumes {
			if v.Type == "bind" {
				if v.Volume != nil || v.Image != nil || v.Tmpfs != nil || v.Consistency != "" || v.Bind != nil && (v.Bind.SELinux != "" || v.Bind.Propagation != "" || v.Bind.Recursive != "") {
					return fmt.Errorf("%s 不支持共享目录的重标记、传播或其他挂载选项", n)
				}
				source := v.Source
				if source == "." || strings.HasPrefix(source, "./") {
					if f.Directory == "" {
						return fmt.Errorf("%s 使用了相对挂载，请先选择项目目录（.）", n)
					}
					source = f.Directory
					if v.Source != "." && v.Source != "./" {
						source += "/" + strings.TrimPrefix(v.Source, "./")
					}
					if !engine.SharePath(source) {
						return fmt.Errorf("%s 的相对挂载路径无效，不能包含上级、隐藏或空目录", n)
					}
					m.Relative = append(m.Relative, len(q.Shares))
				} else if !engine.SharePath(source) {
					return fmt.Errorf("%s 请使用已授权的 NAS 绝对路径或项目目录下的 ./子目录", n)
				}
				q.Shares = append(q.Shares, engine.ShareMount{Source: source, Target: v.Target, Writable: !v.ReadOnly})
				continue
			}
			_, declared := p.Volumes[v.Source]
			if v.Type != "volume" || !declared || v.Bind != nil || v.Volume != nil && (v.Volume.NoCopy || v.Volume.Subpath != "" || len(v.Volume.Labels) > 0) || v.Consistency != "" {
				return fmt.Errorf("%s 仅支持已声明的命名卷或已授权的共享目录", n)
			}
			vol := prefix + v.Source
			if !slices.Contains(plan.Volumes, vol) {
				plan.Volumes = append(plan.Volumes, vol)
			}
			m.Mounts = append(m.Mounts, engine.ProjectMount{Name: vol, Path: v.Target, ReadOnly: v.ReadOnly})
		}
		q.Image = strings.Repeat("0", 64)
		args, e := q.Args()
		if e != nil {
			if !errors.Is(e, engine.ErrInvalid) {
				return fmt.Errorf("%s: %w", n, e)
			}
			return fmt.Errorf("%s 的 CPU 绑定、挂载目录、环境变量、重启策略或资源限制无效", n)
		}
		b, _ := json.Marshal(q)
		if len(b) > 96<<10 || strings.Contains(strings.Join(args, ""), "\x00") {
			return fmt.Errorf("%s 参数过长或含空字符", n)
		}
		q.Image = ""
		plan.Services = append(plan.Services, Service{Name: n, Image: img, Depends: deps, Request: q})
		done[n] = true
		return nil
	}
	for _, n := range slices.Sorted(maps.Keys(p.Services)) {
		if e := visit(n); e != nil {
			return Plan{}, e
		}
	}
	return plan, nil
}

// An explicit service override fully replaces the project default. Reject
// malformed values instead of silently dropping the proxy.
func serviceProxy(value any) (engine.RuntimeProxy, error) {
	var p engine.RuntimeProxy
	if off, ok := value.(bool); ok && !off {
		return p, nil
	}
	m, ok := value.(map[string]any)
	invalid := errors.New("x-nekopod-proxy 应为 false 或含 url 和可选 no_proxy、mode 的映射")
	if !ok {
		return p, invalid
	}
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			return p, invalid
		}
		switch k {
		case "url":
			p.Endpoint = s
		case "mode":
			if s != "transparent" && s != "env" {
				return p, invalid
			}
			p.Transparent = s == "transparent"
		case "no_proxy":
			p.NoProxy = s
		default:
			return p, invalid
		}
	}
	if p.Endpoint == "" {
		return p, invalid
	}
	return p, p.Validate()
}
