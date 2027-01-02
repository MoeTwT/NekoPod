package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// ImagePorts only inspects local image metadata. EXPOSE is a hint, not
// permission to publish a port on the host.
func ImagePorts(ctx context.Context, target string) ([]string, error) {
	if !ValidImageID(target) {
		return nil, ErrInvalid
	}
	raw, err := Run(ctx, nil, "image", "inspect", "--format", "{{json .Config.ExposedPorts}}", target)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exposed map[string]json.RawMessage
	if err != nil || json.Unmarshal([]byte(raw), &exposed) != nil {
		return nil, errors.New("无法读取镜像声明的端口")
	}
	ports := make([]string, 0, min(len(exposed), 32))
	for key := range exposed {
		number, proto, _ := strings.Cut(key, "/")
		if proto != "tcp" && proto != "udp" && proto != "sctp" {
			continue
		}
		port, err := strconv.ParseUint(number, 10, 16)
		if err != nil || port == 0 || number[0] == '0' {
			continue
		}
		ports = append(ports, key)
	}
	slices.SortFunc(ports, func(a, b string) int {
		// Canonical decimal numbers sort by digit count then lexically.
		return cmp.Or(cmp.Compare(strings.IndexByte(a, '/'), strings.IndexByte(b, '/')), strings.Compare(a, b))
	})
	return ports[:min(len(ports), 32)], nil
}
