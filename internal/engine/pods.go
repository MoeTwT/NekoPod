package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

const podLabel = "io.nekopod.managed"

func (q Request) networkArgs(a []string) ([]string, error) {
	if !name.MatchString(q.Network) || slices.Contains([]string{"private", "host", "ns", "slirp4netns", "pasta", "container", "pod"}, q.Network) {
		return nil, ErrInvalid
	}
	a = append(a, "--network", q.Network)
	var ports []Binding
	if q.Managed != nil {
		ports = q.Managed.Ports
	}
	if q.Port != 0 || q.HostPort != 0 {
		ports = append(ports, Binding{q.HostPort, q.Port, q.Loopback, "tcp"})
	}
	if len(ports) > 16 {
		return nil, ErrInvalid
	}
	for _, p := range ports {
		if q.Network == "none" || p.Port < 1 || p.Port > 65535 || p.HostPort < 1024 || p.HostPort > 65535 || (p.Protocol != "tcp" && p.Protocol != "udp") {
			return nil, ErrInvalid
		}
		addr := "0.0.0.0"
		if p.Loopback {
			addr = "127.0.0.1"
		}
		a = append(a, "-p", fmt.Sprintf("%s:%d:%d/%s", addr, p.HostPort, p.Port, p.Protocol))
	}
	return a, nil
}

type podRow struct {
	Id, Name, Status, InfraId string
	Labels                    map[string]string
	Containers                []struct{ Id string }
}
type Pod struct {
	Id, Name, Status string
	Members          int
	Managed          bool
}

func parsePods(raw string) ([]Pod, error) {
	var rows []podRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, err
	}
	pods := make([]Pod, 0, len(rows))
	for _, r := range rows {
		p := Pod{Id: r.Id, Name: r.Name, Status: r.Status}
		for _, c := range r.Containers {
			if c.Id == r.InfraId && id.MatchString(c.Id) {
				p.Managed = r.Labels[podLabel] == "1"
			} else {
				p.Members++
			}
		}
		pods = append(pods, p)
	}
	return pods, nil
}

// Validate the full ID again at execution time. Never remove stopped members implicitly.
func CheckPod(ctx context.Context, q Request) error {
	target := q.Target
	if q.Action == "create" {
		target = q.Pod
	}
	raw, err := Run(ctx, nil, "pod", "ps", "--format", "json")
	if err != nil {
		return err
	}
	pods, err := parsePods(raw)
	if err != nil {
		return err
	}
	return checkPod(pods, target, q.Action)
}
func checkPod(pods []Pod, target, action string) error {
	for _, p := range pods {
		if p.Id == target && p.Managed {
			if action == "pod-rm" && p.Members != 0 {
				return errors.New("请先移除该 Pod 的所有成员容器")
			}
			return nil
		}
	}
	return errors.New("该 Pod 已不存在或不由 NekoPod 管理")
}
