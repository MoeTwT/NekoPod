package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type ProjectSample struct {
	Id, CPU, Memory, Network string
}

// Read all running members in one sample. Never call stats without IDs: that
// would sample unrelated workloads, including when a project has just stopped.
func ProjectStats(ctx context.Context, owner string) ([]ProjectSample, error) {
	if !projectID.MatchString(owner) {
		return nil, ErrInvalid
	}
	rows, err := Activity(ctx)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	args := []string{"stats", "--no-stream", "--no-trunc", "--format", "json"}
	for _, c := range rows {
		if c.Owner == owner && c.State == "running" && id.MatchString(c.Id) {
			selected[c.Id] = true
			args = append(args, c.Id)
		}
	}
	result := []ProjectSample{}
	if len(selected) == 0 {
		return result, nil
	}
	raw, err := Run(ctx, nil, args...)
	var samples []struct {
		ID      string
		CPU     string `json:"cpu_percent"`
		Memory  string `json:"mem_usage"`
		Network string `json:"net_io"`
	}
	if err != nil || json.Unmarshal([]byte(raw), &samples) != nil {
		return nil, errors.New("暂时无法获取项目统计数据")
	}
	for _, s := range samples {
		if selected[s.ID] {
			used, _, _ := strings.Cut(s.Memory, " / ")
			result = append(result, ProjectSample{s.ID, s.CPU, used, s.Network})
		}
	}
	return result, nil
}
