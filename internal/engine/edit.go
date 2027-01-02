package engine

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
)

var ErrUnsupported = errors.New("无法完整还原此容器。仅支持由 NekoPod 创建且配置受支持的独立容器或 Pod 成员")

// DecodeCreate accepts only our own canonical argument grammar. Never replay
// arbitrary inspect arguments, even for an administrator.
func DecodeCreate(argv []string) (Request, error) {
	var q Request
	if len(argv) < 2 {
		return q, ErrUnsupported
	}
	args := argv[1:]
	if args[0] == "create" {
		args = append([]string{"run", "-d"}, args[1:]...)
	}
	if len(args) < 8 {
		return q, ErrUnsupported
	}
	q.Action = "create"
	q.Target = args[6]
	q.Loopback = true
	for i := 7; i < len(args); i++ {
		a := args[i]
		if id.MatchString(a) {
			q.Image = a
			q.Command = args[i+1:]
			generated, err := q.Args()
			if err != nil || !slices.Equal(args, generated) {
				return Request{}, ErrUnsupported
			}
			return q, nil
		}
		key, v, inline := strings.Cut(a, "=")
		if !inline {
			i++
			if i >= len(args) {
				return Request{}, ErrUnsupported
			}
			v = args[i]
		}
		switch key {
		case "--network":
			q.Network = v
		case "--pod":
			q.Pod = v
		case "--annotation":
			value, ok := strings.CutPrefix(v, tcpproxy.Annotation+"=")
			if !ok {
				return Request{}, ErrUnsupported
			}
			endpoint, bypass, _ := strings.Cut(value, "|")
			q.RuntimeProxy = RuntimeProxy{Endpoint: endpoint, NoProxy: bypass, Transparent: true}
		case "--label":
			// Only accept our own block and verify the full regenerated argv below.
			end := i + 2*len(runtimeKeys)
			if v != runtimeProxyLabel || end >= len(args) {
				return Request{}, ErrUnsupported
			}
			q.RuntimeProxy = RuntimeProxy{Endpoint: strings.TrimPrefix(args[i+2], "HTTP_PROXY="), NoProxy: strings.TrimPrefix(args[end], "no_proxy=")}
			i = end
		case "--env":
			q.Env = append(q.Env, v)
		case "--memory":
			q.Memory, _ = strconv.Atoi(strings.TrimSuffix(v, "m"))
		case "--cpu-shares":
			q.CPUShares, _ = strconv.Atoi(v)
		case "--cpuset-cpus":
			q.CPUSet = v
		case "--pids-limit":
			q.PidsLimit, _ = strconv.Atoi(v)
		case "--cpus":
			q.CPUMilli, _ = strconv.Atoi(strings.Replace(v, ".", "", 1))
		case "-p":
			parts := strings.Split(v, ":")
			if len(parts) != 3 {
				return Request{}, ErrUnsupported
			}
			q.Loopback = parts[0] == "127.0.0.1"
			q.HostPort, _ = strconv.Atoi(parts[1])
			q.Port, _ = strconv.Atoi(strings.TrimSuffix(parts[2], "/tcp"))
		case "-v":
			q.Volume, v, _ = strings.Cut(v, ":")
			q.Mount, q.ReadOnly = strings.CutSuffix(v, ":ro")
		case "--mount":
			parts := strings.Split(v, ",")
			if len(parts) != 8 {
				return Request{}, ErrUnsupported
			}
			q.Shares = append(q.Shares, ShareMount{Source: strings.TrimPrefix(parts[1], "src="), Target: strings.TrimPrefix(parts[2], "dst="), Writable: parts[7] == "rw"})
		default:
			return Request{}, ErrUnsupported
		}
	}
	return Request{}, ErrUnsupported
}
