package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOperationHistory(t *testing.T) {
	var h operationHistory
	var q projectRequest
	q.Action = "registry-login"
	h.record(q, nil)
	q.Action = "logs"
	h.record(q, nil)
	if len(h.list()) != 0 {
		t.Fatal("unexpected read or credential history")
	}
	q.Action = "project-save"
	q.Target = "/sensitive/path"
	for i := 0; i < historyLimit+3; i++ {
		h.record(q, nil)
	}
	p := newTaskProgress("检查项目状态")
	h.add("job", "project-delete", "demo", "running", p)
	before := h.list()
	p.finish("操作完成")
	h.finish("job", false, false)
	entries := h.list()
	raw, err := json.Marshal(entries)
	if err != nil || len(entries) != historyLimit || before[0].State != "running" || entries[0].State != "success" || strings.Contains(string(raw), "sensitive") || !strings.Contains(string(raw), "操作完成") {
		t.Fatal("invalid task history")
	}
}
