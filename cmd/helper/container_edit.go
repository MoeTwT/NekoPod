package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type containerSource struct {
	ID, Revision, State string
	spec                engine.Request
}

type containerView struct {
	Spec            engine.Request
	Revision, State string
	ArgumentCount   int
}

type containerInspect struct {
	ID, Name, Image, Pod string
	IsInfra              bool
	State                struct{ Status, StartedAt, FinishedAt string }
	Config               struct {
		CreateCommand []string
		Labels        map[string]string
	}
	HostConfig      struct{ RestartPolicy struct{ Name string } }
	NetworkSettings struct{ Networks map[string]json.RawMessage }
	Mounts          []struct {
		Type, Name, Source, Destination string
		RW                              bool
	}
}

func inspectSource(ctx context.Context, id string) (containerSource, error) {
	c, e := inspectContainer(ctx, id)
	if e != nil {
		return containerSource{}, e
	}
	return c.source()
}
func inspectContainer(ctx context.Context, id string) (containerInspect, error) {
	if !ownerID.MatchString(id) {
		return containerInspect{}, engine.ErrInvalid
	}
	raw, e := engine.Run(ctx, nil, "container", "inspect", id)
	var rows []containerInspect
	if e != nil || json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != 1 || rows[0].ID != id {
		return containerInspect{}, errors.New("无法读取容器，请刷新列表")
	}
	return rows[0], nil
}

func (c containerInspect) source() (containerSource, error) {
	var empty containerSource
	for _, label := range []string{"io.nekopod.project-id", "com.docker.compose.project", "io.podman.compose.project"} {
		if _, ok := c.Config.Labels[label]; ok {
			return empty, errors.New("请在所属 Compose 项目中修改配置并部署")
		}
	}
	if c.IsInfra || !slices.Contains([]string{"running", "exited", "stopped", "created", "configured"}, c.State.Status) {
		return empty, errors.New("此容器的当前状态不支持重建")
	}
	q, e := engine.DecodeCreate(c.Config.CreateCommand)
	if e != nil || c.Name != q.Target || c.Image != q.Image || c.Pod != q.Pod || !slices.Contains([]string{"", "no"}, c.HostConfig.RestartPolicy.Name) {
		return empty, engine.ErrUnsupported
	}
	seen := map[string]bool{}
	for _, entry := range q.Env {
		key, _, _ := strings.Cut(entry, "=")
		if seen[key] {
			return empty, engine.ErrUnsupported
		}
		seen[key] = true
	}
	for n := range c.NetworkSettings.Networks {
		if q.Pod == "" && n != q.Network {
			return empty, engine.ErrUnsupported
		}
	}
	// Image-declared anonymous volumes cannot safely be inferred from argv.
	expected := len(q.Shares)
	if q.Volume != "" {
		expected++
	}
	if len(c.Mounts) != expected {
		return empty, errors.New("存在匿名卷或额外挂载，无法安全重建")
	}
	for _, m := range c.Mounts {
		if m.Type == "volume" && q.Volume != "" && m.Name == q.Volume && m.Destination == q.Mount && m.RW != q.ReadOnly {
			continue
		}
		if m.Type != "bind" || !slices.Contains(q.Shares, engine.ShareMount{Source: m.Source, Target: m.Destination, Writable: m.RW}) {
			return empty, engine.ErrUnsupported
		}
	}
	// Container IDs are immutable. State timestamps also invalidate previews on restart.
	revision := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(c.ID, c.State))))
	return containerSource{c.ID, revision, c.State.Status, q}, nil
}
func (c containerSource) view() containerView {
	s := c.spec
	s.Command = nil
	s.Env = []string{}
	for _, v := range c.spec.Env {
		k, _, _ := strings.Cut(v, "=")
		s.Env = append(s.Env, k)
	}
	return containerView{s, c.Revision, c.State, len(c.spec.Command)}
}

var staleEdit = errors.New("容器已变化，请关闭后重新编辑")

func (c containerSource) resolve(q projectRequest) (engine.Request, error) {
	if q.Revision != c.Revision {
		return engine.Request{}, staleEdit
	}
	if q.Spec == nil {
		return engine.Request{}, engine.ErrInvalid
	}
	s := *q.Spec
	if s.Target != c.spec.Target || s.Pod != c.spec.Pod || (q.KeepOld && s.Pod != "") {
		return engine.Request{}, engine.ErrInvalid
	}
	if s.Managed != nil || s.Proxy != "" || (s.Action != "" && s.Action != "create") {
		return engine.Request{}, engine.ErrInvalid
	}
	s.Action = "create"
	if q.KeepCommand {
		if len(s.Command) > 0 {
			return engine.Request{}, engine.ErrInvalid
		}
		s.Command = c.spec.Command
	}
	for _, v := range s.Command {
		if strings.ContainsRune(v, 0) {
			return engine.Request{}, engine.ErrInvalid
		}
	}
	values := map[string]string{}
	for _, v := range c.spec.Env {
		k, _, _ := strings.Cut(v, "=")
		values[k] = v
	}
	s.Env = slices.Clone(s.Env)
	seen := map[string]bool{}
	for i, v := range s.Env {
		k, _, replace := strings.Cut(v, "=")
		if seen[k] || strings.ContainsRune(v, 0) {
			return engine.Request{}, errors.New("环境变量重复或格式错误")
		}
		seen[k] = true
		if !replace {
			if values[k] == "" {
				return engine.Request{}, errors.New("新增环境变量请使用 KEY=value 格式")
			}
			s.Env[i] = values[k]
		}
	}
	if _, e := s.Args(); e != nil {
		return engine.Request{}, e
	}
	return s, nil
}

func (c containerSource) preflight(snapshot engine.Snapshot, s engine.Request) error {
	if !slices.ContainsFunc(snapshot.Images, func(i engine.Image) bool { return i.Id == s.Image }) {
		return errors.New("本地镜像不存在，请先拉取镜像")
	}
	if s.Volume != "" && !slices.ContainsFunc(snapshot.Volumes, func(v engine.Volume) bool { return v.Name == s.Volume && v.Owner == "" }) {
		return errors.New("命名卷不存在或由项目管理")
	}
	if s.Pod != "" {
		if !slices.ContainsFunc(snapshot.Pods, func(p engine.Pod) bool { return p.Id == s.Pod && p.Managed }) {
			return errors.New("所属 Pod 不可用")
		}
	} else if s.Network != "none" && !slices.ContainsFunc(snapshot.Networks, func(n engine.Network) bool { return n.Name == s.Network && n.Owner == "" }) {
		return errors.New("网络不存在或由项目管理")
	}
	if e := snapshot.Limits.Check(s); e != nil {
		return e
	}
	if e := shares.check(s.Shares); e != nil {
		return e
	}
	if s.HostPort != 0 {
		busy := errors.New("NAS 端口已占用或不可用")
		for _, other := range snapshot.Containers {
			if other.Id == c.ID || (other.State != "running" && other.State != "paused") {
				continue
			}
			for _, p := range other.Ports {
				if p.HostPort == s.HostPort && p.Protocol != "udp" {
					return busy
				}
			}
		}
		if c.State != "running" || c.spec.HostPort != s.HostPort || c.spec.Loopback != s.Loopback {
			if checkBinding(engine.Binding{HostPort: s.HostPort, Port: s.Port, Loopback: s.Loopback, Protocol: "tcp"}) != nil {
				return busy
			}
		}
	}
	return nil
}

func editContainer(ctx context.Context, q projectRequest) (any, error) {
	c, e := inspectSource(ctx, q.Target)
	if e != nil {
		return nil, e
	}
	switch q.Action {
	case "container-config":
		return c.view(), nil
	case "container-preview", "container-rebuild":
	default:
		return nil, engine.ErrInvalid
	}
	s, e := c.resolve(q)
	if e != nil {
		return nil, e
	}
	status, e := engine.Status(ctx)
	if e != nil {
		return nil, errors.New("无法检查本机引擎状态")
	}
	if e = c.preflight(status, s); e != nil {
		return nil, e
	}
	if q.Action == "container-preview" {
		return changes(c.spec, s), nil
	}
	if q.Confirm != c.spec.Target {
		return nil, errors.New("请输入原容器名称确认重建")
	}
	now, e := inspectSource(ctx, c.ID)
	if e != nil || now.Revision != c.Revision {
		return nil, staleEdit
	}
	result, e := c.rebuild(ctx, s, q.KeepOld, runPodman)
	engine.Audit(q.Action, c.ID, e == nil)
	return result, e
}

type detailsView struct {
	StartedAt, Restart string
	Mounts             []engine.ShareMount
}

func (c containerInspect) details() detailsView {
	result := detailsView{StartedAt: c.State.StartedAt, Restart: c.HostConfig.RestartPolicy.Name}
	for _, m := range c.Mounts {
		src := ""
		switch m.Type {
		case "bind":
			if !engine.SharePath(m.Source) {
				continue
			}
			src = m.Source
		case "volume":
			src = m.Name
		default:
			continue
		}
		result.Mounts = append(result.Mounts, engine.ShareMount{Source: src, Target: m.Destination, Writable: m.RW})
	}
	return result
}
