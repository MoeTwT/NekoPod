package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type editChange struct{ Field, Before, After string }

func changes(a, b engine.Request) []editChange {
	out := []editChange{}
	add := func(key string, x, y any) {
		if x != y {
			out = append(out, editChange{key, fmt.Sprint(x), fmt.Sprint(y)})
		}
	}
	port := func(s engine.Request) string {
		if s.HostPort == 0 {
			return ""
		}
		host := "全部 IPv4"
		if s.Loopback {
			host = "仅本机"
		}
		return fmt.Sprintf("%s %d → %d", host, s.HostPort, s.Port)
	}
	mounts := func(s engine.Request) string {
		var lines []string
		mount := func(src, dst string, rw bool) {
			mode := "只读"
			if rw {
				mode = "读写"
			}
			lines = append(lines, src+" → "+dst+" ("+mode+")")
		}
		if s.Volume != "" {
			mount(s.Volume, s.Mount, !s.ReadOnly)
		}
		for _, m := range s.Shares {
			mount(m.Source, m.Target, m.Writable)
		}
		return strings.Join(lines, "\n")
	}
	add("镜像 ID", a.Image, b.Image)
	add("网络", a.Network, b.Network)
	if a.RuntimeProxy.Transparent != b.RuntimeProxy.Transparent {
		state := func(on bool) string {
			if on {
				return "启用"
			}
			return "关闭"
		}
		add("透明代理（IPv4 TCP）", state(a.RuntimeProxy.Transparent), state(b.RuntimeProxy.Transparent))
	}
	add("运行时代理", a.RuntimeProxy.Endpoint, b.RuntimeProxy.Endpoint)
	add("代理绕过列表", a.RuntimeProxy.NoProxy, b.RuntimeProxy.NoProxy)
	add("TCP 端口", port(a), port(b))
	add("挂载", mounts(a), mounts(b))
	add("内存 MiB", a.Memory, b.Memory)
	add("CPU 权重", a.CPUShares, b.CPUShares)
	add("CPU 上限（千分之一核）", a.CPUMilli, b.CPUMilli)
	add("绑定 CPU", a.CPUSet, b.CPUSet)
	add("进程数上限", a.PidsLimit, b.PidsLimit)
	if !slices.Equal(a.Command, b.Command) {
		add("启动命令", fmt.Sprintf("原配置（%d 项）", len(a.Command)), fmt.Sprintf("新配置（%d 项）", len(b.Command)))
	}
	old := map[string]string{}
	for _, v := range a.Env {
		k, _, _ := strings.Cut(v, "=")
		old[k] = v
	}
	for _, v := range b.Env {
		k, _, _ := strings.Cut(v, "=")
		if old[k] == "" {
			add("环境变量 "+k, "", "新增")
		} else if old[k] != v {
			add("环境变量 "+k, "原值", "替换")
		}
		delete(old, k)
	}
	for _, v := range a.Env {
		k, _, _ := strings.Cut(v, "=")
		if old[k] != "" {
			add("环境变量 "+k, "原值", "删除")
		}
	}
	return out
}
