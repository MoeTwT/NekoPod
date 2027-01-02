package engine

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

const ownerLabel = "io.nekopod.project-id"

type ProjectMount struct {
	Name, Path string
	ReadOnly   bool
}
type Binding struct {
	HostPort, Port int
	Loopback       bool
	Protocol       string
}
type Managed struct {
	ProjectDir, User                 string
	Relative                         []int
	Ports                            []Binding
	Owner, Project, Service, Restart string
	Entrypoint                       []string
	Mounts                           []ProjectMount
	ReadOnly                         bool
}

var projectID = regexp.MustCompile("^[a-f0-9]{24}$")
var restartPolicy = regexp.MustCompile("^(no|always|unless-stopped|on-failure(:[1-9][0-9]{0,3})?)?$")

// Only the project planner can supply ownership and service metadata.
func (m Managed) args(a []string) ([]string, error) {
	if !projectID.MatchString(m.Owner) || !name.MatchString(m.Project) {
		return nil, ErrInvalid
	}
	a = append(a, "--label", ownerLabel+"="+m.Owner, "--label", "com.docker.compose.project="+m.Project)
	if m.Service == "" {
		return a, nil
	}
	if !name.MatchString(m.Service) || !restartPolicy.MatchString(m.Restart) {
		return nil, ErrInvalid
	}
	a = append(a, "--network-alias", m.Service, "--label", "com.docker.compose.service="+m.Service)
	if m.User != "" {
		parts := strings.Split(m.User, ":")
		for _, v := range parts {
			n, e := strconv.ParseUint(v, 10, 32)
			if len(parts) > 2 || e != nil || n >= 1<<32-1 || strconv.FormatUint(n, 10) != v {
				return nil, errors.New("user 请填写数字 UID 或 UID:GID")
			}
		}
		a = append(a, "--user="+m.User)
	}
	if m.Restart != "" {
		a = append(a, "--restart="+m.Restart)
	}
	if m.ReadOnly {
		a = append(a, "--read-only")
	}
	if m.Entrypoint != nil {
		b, _ := json.Marshal(m.Entrypoint)
		a = append(a, "--entrypoint", string(b))
	}
	for _, v := range m.Mounts {
		if !name.MatchString(v.Name) || !mount.MatchString(v.Path) {
			return nil, ErrInvalid
		}
		spec := v.Name + ":" + v.Path
		if v.ReadOnly {
			spec += ":ro"
		}
		a = append(a, "-v", spec)
	}
	return a, nil
}

// Keep arbitrary image and user labels out of status and MCP responses.
func projectLabels(raw string, set func(int, string, string)) error {
	var rows []struct{ Labels map[string]string }
	if e := json.Unmarshal([]byte(raw), &rows); e != nil {
		return e
	}
	for i, r := range rows {
		if id := r.Labels[ownerLabel]; projectID.MatchString(id) {
			set(i, id, r.Labels["com.docker.compose.service"])
		}
	}
	return nil
}
