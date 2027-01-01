package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

const portsFile = "data/enhanced-ports.json"
const monitor = "data/enhanced-monitor.sock"

var ownerID = regexp.MustCompile("^[a-f0-9]{64}$")

type mapping struct {
	Port     int
	Loopback bool
}

func (m mapping) address() string {
	if m.Loopback {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}
func (m mapping) rule(add bool) (string, error) {
	if m.Port < 1024 || m.Port > 65535 {
		return "", engine.ErrInvalid
	}
	if add {
		return fmt.Sprintf("hostfwd_add nat tcp:%s:%d-10.0.2.15:%d", m.address(), m.Port, m.Port), nil
	}
	return fmt.Sprintf("hostfwd_remove nat tcp:%s:%d", m.address(), m.Port), nil
}

// QMP is only accessible to the host helper. Neither clients nor the guest
// supply monitor commands, IP addresses or forwarding destinations.
func (m mapping) apply(add bool) error {
	rule, err := m.rule(add)
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("unix", monitor, 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	enc, dec := json.NewEncoder(c), json.NewDecoder(io.LimitReader(c, 65536))
	var greeting struct{ QMP json.RawMessage }
	if dec.Decode(&greeting) != nil || greeting.QMP == nil {
		return errors.New("QMP unavailable")
	}
	for _, msg := range []map[string]any{{"execute": "qmp_capabilities"}, {"execute": "human-monitor-command", "arguments": map[string]string{"command-line": rule}}} {
		if e := enc.Encode(msg); e != nil {
			return e
		}
		var r struct {
			Return json.RawMessage
			Event  string
		}
		for {
			r.Event = ""
			if e := dec.Decode(&r); e != nil {
				return e
			}
			if r.Event == "" {
				break
			}
		}
		if r.Return == nil {
			return errors.New("QMP rejected request")
		}
		if msg["execute"] == "human-monitor-command" {
			var output string
			if json.Unmarshal(r.Return, &output) != nil || (add && output != "") || (!add && !strings.Contains(output, "removed")) {
				return fmt.Errorf("无法设置 NAS 端口 %d，请检查端口占用", m.Port)
			}
		}
	}
	return nil
}

type portSet map[string]mapping

func readPorts() (portSet, error) {
	p := portSet{}
	raw, e := os.ReadFile(portsFile)
	if os.IsNotExist(e) {
		return p, nil
	}
	if e != nil {
		return nil, e
	}
	if json.Unmarshal(raw, &p) != nil || p == nil {
		return nil, errors.New("端口配置无效")
	}
	seen := make(map[int]bool)
	for id, m := range p {
		if _, e := m.rule(true); e != nil || !ownerID.MatchString(id) || seen[m.Port] {
			return nil, engine.ErrInvalid
		}
		seen[m.Port] = true
	}
	return p, nil
}
func (p portSet) save() error {
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	if e = os.WriteFile(portsFile+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(portsFile+".tmp", portsFile)
}
func (s *session) request(ctx context.Context, q engine.Request) (json.RawMessage, error) {
	if (q.Action == "create" || q.Action == "pod-create") && q.HostPort != 0 {
		m := mapping{q.HostPort, q.Loopback}
		for _, existing := range s.ports {
			if existing.Port == m.Port {
				return nil, fmt.Errorf("增强引擎已保留端口 %d", m.Port)
			}
		}
		if e := m.apply(true); e != nil {
			return nil, e
		}
		q.Loopback = false // Loopback is enforced at the NAS listener, outside the guest.
		v, e := s.exchange(ctx, q)
		if e != nil {
			_ = m.apply(false)
			return nil, e
		}
		var id string
		if json.Unmarshal(v, &id) != nil || !ownerID.MatchString(id) {
			_ = m.apply(false)
			return nil, errors.New("无法确认端口所属对象")
		}
		s.ports[id] = m
		if err := s.ports.save(); err != nil {
			delete(s.ports, id)
			_ = m.apply(false)
			return nil, errors.New("对象已创建，但端口保存失败，请检查数据盘")
		}
		return v, nil
	}
	v, e := s.exchange(ctx, q)
	if e == nil && (q.Action == "rm" || q.Action == "pod-rm") {
		if m, ok := s.ports[q.Target]; ok {
			delete(s.ports, q.Target)
			if !s.failed[m.Port] {
				e = m.apply(false)
			}
			delete(s.failed, m.Port)
			if err := s.ports.save(); err != nil {
				return nil, err
			}
		}
	}
	return v, e
}
