package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
)

func checkPrimaryNetwork(nets []engine.Network, q engine.Request) error {
	for _, n := range nets {
		if n.Name != q.Network || !(n.Editable || n.Name == "nekopod" && n.Driver == "bridge" && n.Owner == "") {
			continue
		}
		if n.IPv6Enabled && q.RuntimeProxy.Transparent {
			return errors.New("透明代理仅支持 IPv4 网桥，请更换网络")
		}
		return nil
	}
	return errors.New("网络不存在或由系统、项目管理")
}

type networkMember struct {
	Id        string
	Connected bool
	Reason    string
}

// Only expose ID, membership and a fixed reason. Inspect data can include
// environment values, annotations and a sensitive command line.
func memberOf(c containerInspect, name string) networkMember {
	nets := c.NetworkSettings.Networks
	_, connected := nets[name]
	m := networkMember{Id: c.ID, Connected: connected}
	_, transparent := c.Config.Annotations[tcpproxy.Annotation]
	switch {
	case c.IsInfra || c.Pod != "":
		m.Reason = "Pod 共享网络"
	case transparent:
		m.Reason = "已开启透明代理"
	case c.HostConfig.NetworkMode != "bridge" || len(nets) == 0:
		m.Reason = "仅支持网桥模式"
	case !slices.Contains([]string{"running", "exited", "stopped", "configured", "created"}, c.State.Status):
		m.Reason = "当前状态不支持修改网络"
	case connected && len(nets) == 1:
		m.Reason = "不能断开最后一个网络"
	default:
		// NekoPod emits the primary network explicitly before the image
		// and its arguments, both for standalone and Compose containers.
		argv := c.Config.CreateCommand
		i := slices.Index(argv, "--network")
		image := slices.IndexFunc(argv, func(arg string) bool { return strings.TrimPrefix(arg, "sha256:") == c.Image })
		if i < 0 || !ownerID.MatchString(c.Image) || i+1 >= image {
			m.Reason = "无法确认原始网络"
		} else if _, ok := nets[argv[i+1]]; !ok {
			m.Reason = "原始网络已变化"
		} else if name == argv[i+1] {
			m.Reason = "不能断开原始网络"
		}
	}
	return m
}

func inspectMembers(ctx context.Context, network string, ids []string, run podmanCall) ([]networkMember, error) {
	members := make([]networkMember, 0, len(ids))
	for batch := range slices.Chunk(ids, 8) {
		raw, err := run(ctx, append([]string{"container", "inspect"}, batch...)...)
		var rows []containerInspect
		if err != nil || json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != len(batch) {
			return nil, errors.New("无法核对容器网络，请刷新后重试")
		}
		for i, c := range rows {
			if c.ID != batch[i] {
				return nil, errors.New("容器已变化，请刷新后重试")
			}
			members = append(members, memberOf(c, network))
		}
	}
	return members, nil
}

// The caller holds the engine write lock for all mutations. Validate the
// complete selection before the first change, using a fresh inspect snapshot.
func networkAPI(ctx context.Context, q projectRequest) (any, error) {
	if q.Action == "network-rm" && q.Revision == "" {
		return nil, errors.New("缺少网络 ID，请刷新 NekoPod 网页后再删除")
	}
	if q.Target == "" || !ownerID.MatchString(q.Revision) {
		return nil, engine.ErrInvalid
	}
	if q.Action == "network-connect" || q.Action == "network-disconnect" {
		if len(q.Targets) == 0 || len(q.Targets) > 32 {
			return nil, errors.New("每次请选择 1 至 32 个容器")
		}
		for i, id := range q.Targets {
			if !ownerID.MatchString(id) || slices.Contains(q.Targets[:i], id) {
				return nil, engine.ErrInvalid
			}
		}
	} else if len(q.Targets) != 0 || (q.Action != "network-rm" && q.Action != "network-members") {
		return nil, engine.ErrInvalid
	}
	nets, err := engine.Networks(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(nets, func(n engine.Network) bool { return n.Name == q.Target })
	if i < 0 || !nets[i].Editable || nets[i].Id != q.Revision {
		return nil, errors.New("网络已变化或受保护，请刷新后重试")
	}
	n := nets[i]
	switch q.Action {
	case "network-rm":
		// Podman 5.8 checks container membership against the literal name,
		// even when its remove command accepts an ID. Use the exact name
		// after revision validation so the in-use check is always applied.
		if _, err = runPodman(ctx, "network", "rm", n.Name); err != nil {
			return nil, errors.New("删除失败，请检查是否还有容器或 Pod 使用此网络")
		}
		return n.Name, nil
	case "network-members":
		containers, err := engine.Activity(ctx)
		if err != nil {
			return nil, errors.New("无法读取容器列表")
		}
		var ids []string
		for _, c := range containers {
			if ownerID.MatchString(c.Id) {
				ids = append(ids, c.Id)
			}
		}
		return inspectMembers(ctx, n.Name, ids, runPodman)
	default:
		return changeMembers(ctx, n, q.Targets, q.Action == "network-disconnect", runPodman)
	}
}

func changeMembers(ctx context.Context, n engine.Network, ids []string, disconnect bool, run podmanCall) (any, error) {
	members, err := inspectMembers(ctx, n.Name, ids, run)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.Reason != "" {
			return nil, fmt.Errorf("容器 %s：%s", m.Id[:12], m.Reason)
		}
		if m.Connected != disconnect {
			return nil, errors.New("容器网络连接已变化，请刷新后重试")
		}
	}
	op := "connect"
	if disconnect {
		op = "disconnect"
	}
	for i, m := range members {
		if _, err := run(ctx, "network", op, n.Id, m.Id); err != nil {
			// Network changes are not atomic. Do not attempt an implicit
			// disconnection or reconnect with possibly different IPs.
			return nil, fmt.Errorf("已处理 %d/%d 个容器，容器 %s 操作失败，请刷新并核对网络连接", i, len(members), m.Id[:12])
		}
	}
	return struct{ Changed int }{len(members)}, nil
}
