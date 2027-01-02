package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

var ownerID = regexp.MustCompile("^[a-f0-9]{64}$")

func (o *operation) prepare(s engine.Snapshot, p compose.Plan, next *release, q projectRequest) error {
	step(o.ctx, "检查端口和挂载目录")
	if e := preflight(o.r.Owner, s, p); e != nil {
		return e
	}
	local := map[string]string{}
	for _, i := range s.Images {
		id := strings.TrimPrefix(i.Id, "sha256:")
		if !ownerID.MatchString(id) {
			continue
		}
		local[id] = id
		for _, n := range i.Names {
			local[n] = id
		}
	}
	pulled := false
	for _, v := range p.Services {
		if q.Action == "project-rollback" {
			if local[next.Images[v.Image]] == "" {
				return fmt.Errorf("原镜像 %s 已移除，无法精确回退", v.Image)
			}
			continue
		}
		if next.Images[v.Image] != "" {
			continue
		}
		id := local[v.Image]
		if id == "" || q.Pull {
			step(o.ctx, "拉取 "+v.Image)
			result, e := pull(o.ctx, o.run, o.policy, v.Image, q.Proxy, o.r.Name)
			if e != nil {
				return fmt.Errorf("拉取 %s 失败: %w", v.Image, e)
			}
			pulled = true
			raw, _ := result.(string)
			id = strings.TrimPrefix(raw, "sha256:")
			if !ownerID.MatchString(id) {
				return errors.New("拉取后无法确认镜像 ID")
			}
		}
		next.Images[v.Image] = id
		step(o.ctx, "镜像就绪 "+v.Image)
	}
	if pulled {
		fresh, e := o.snapshot()
		if e != nil {
			return e
		}
		return preflight(o.r.Owner, fresh, p)
	}
	return nil
}

func (o *operation) resources(s engine.Snapshot, p compose.Plan) error {
	nets, vols := map[string]string{}, map[string]string{}
	for _, n := range s.Networks {
		nets[n.Name] = n.Owner
	}
	for _, v := range s.Volumes {
		vols[v.Name] = v.Owner
	}
	ensure := func(kind, name string, objects map[string]string) error {
		if owner, exists := objects[name]; exists {
			if owner != o.r.Owner {
				return fmt.Errorf("资源 %s 已被占用，无法接管", name)
			}
			return nil
		}
		if kind == "network" {
			step(o.ctx, "创建网络 "+name)
		} else {
			step(o.ctx, "创建存储卷 "+name)
		}
		_, e := o.request(engine.Request{Action: kind + "-create", Target: name, Managed: &engine.Managed{Owner: o.r.Owner, Project: o.r.Name}})
		return e
	}
	if e := ensure("network", p.Network, nets); e != nil {
		return e
	}
	for _, n := range p.Volumes {
		if e := ensure("volume", n, vols); e != nil {
			return e
		}
	}
	return nil
}

// All mutations use full IDs from a fresh snapshot, never a name match.
// Reverse the dependency order on stop; include partial deployments on down.
func (o *operation) control(s engine.Snapshot, p compose.Plan, action string) error {
	rank := map[string]int{}
	for i, v := range p.Services {
		rank[v.Name] = i + 1
	}
	var members []engine.Container
	for _, c := range s.Containers {
		if c.Owner == o.r.Owner {
			members = append(members, c)
		}
	}
	slices.SortStableFunc(members, func(a, b engine.Container) int { return rank[a.Service] - rank[b.Service] })
	if action == "start" || action == "restart" {
		if len(members) != len(p.Services) {
			return errors.New("项目容器不完整，请重新部署")
		}
		for i, c := range members {
			if c.Service != p.Services[i].Name {
				return errors.New("项目服务发生变化，请重新部署")
			}
		}
	}
	if action != "start" {
		for _, c := range slices.Backward(members) {
			if c.State == "running" || c.State == "paused" {
				if c.State == "paused" {
					if e := o.action("unpause", c.Id); e != nil {
						return e
					}
				}
				step(o.ctx, "停止 "+c.Service)
				if e := o.action("stop", c.Id); e != nil {
					return fmt.Errorf("停止 %s: %w", c.Service, e)
				}
			}
			if action == "down" {
				step(o.ctx, "移除 "+c.Service)
				if e := o.action("rm", c.Id); e != nil {
					return fmt.Errorf("移除 %s: %w", c.Service, e)
				}
			}
		}
	}
	if action == "start" || action == "restart" {
		for _, c := range members {
			if action == "start" && c.State == "running" {
				continue
			}
			op := "start"
			if action == "start" && c.State == "paused" {
				op = "unpause"
			}
			step(o.ctx, "启动 "+c.Service)
			if e := o.action(op, c.Id); e != nil {
				return fmt.Errorf("启动 %s: %w", c.Service, e)
			}
		}
	}
	return nil
}

func (o *operation) launch(p compose.Plan, r *release, restore map[string]string) error {
	for _, v := range p.Services {
		q := v.Request
		q.Image = r.Images[v.Image]
		step(o.ctx, "创建容器 "+v.Name)
		result, e := o.request(q)
		if e != nil {
			return fmt.Errorf("创建 %s: %w", v.Name, e)
		}
		id, _ := result.(string)
		if !ownerID.MatchString(id) {
			return errors.New("无法确认新容器 ID")
		}
		if restore == nil || restore[v.Name] == "running" || restore[v.Name] == "paused" {
			step(o.ctx, "启动 "+v.Name)
			if e = o.action("start", id); e != nil {
				return fmt.Errorf("启动 %s: %w", v.Name, e)
			}
			step(o.ctx, "已启动 "+v.Name)
			if restore[v.Name] == "paused" {
				if e = o.action("pause", id); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
func (o *operation) recover(before engine.Snapshot, old, attempt compose.Plan) error {
	step(o.ctx, "部署失败，正在恢复原配置")
	s, e := o.snapshot()
	if e != nil {
		return e
	}
	if e = o.control(s, attempt, "down"); e != nil {
		return e
	}
	if o.r.Active == nil {
		return nil
	}
	states := map[string]string{}
	for _, c := range before.Containers {
		if c.Owner == o.r.Owner {
			states[c.Service] = c.State
		}
	}
	return o.launch(old, o.r.Active, states)
}
