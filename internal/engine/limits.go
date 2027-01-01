package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Limits describes the native cgroup v1 interfaces that are actually mounted.
// A kernel release number alone cannot tell us which controllers are enabled.
type Limits struct {
	CPUs        string
	Quota, Pids bool
}

func readLimit(root, path string) string {
	b, e := os.ReadFile(filepath.Join(root, path))
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func DetectLimits() Limits { return detectLimits("/sys/fs/cgroup", "/proc/self/status") }
func detectLimits(root, status string) Limits {
	var l Limits
	for _, cpu := range []string{"cpu", "cpu,cpuacct", "cpuacct,cpu"} {
		if readLimit(root, cpu+"/cpu.cfs_quota_us") != "" && readLimit(root, cpu+"/cpu.cfs_period_us") != "" {
			l.Quota = true
			break
		}
	}
	l.Pids = readLimit(root, "pids/pids.max") != ""
	// The root pids cgroup can lack pids.max. Check its controller-specific
	// accounting file as well, without creating or writing any cgroup.
	if !l.Pids {
		l.Pids = readLimit(root, "pids/pids.current") != ""
	}
	if readLimit(root, "cpuset/cpuset.cpus") != "" {
		b, _ := os.ReadFile(status)
		for line := range strings.SplitSeq(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
				l.CPUs = strings.TrimSpace(v)
				break
			}
		}
	}
	return l
}

func cpuList(s string) (map[int]bool, error) {
	if len(s) > 1024 || !cpuSet.MatchString(s) {
		return nil, ErrInvalid
	}
	cpus := map[int]bool{}
	for field := range strings.SplitSeq(s, ",") {
		a, b, span := strings.Cut(field, "-")
		lo, _ := strconv.Atoi(a)
		hi := lo
		if span {
			hi, _ = strconv.Atoi(b)
		}
		if hi < lo {
			return nil, ErrInvalid
		}
		for i := lo; i <= hi; i++ {
			if cpus[i] {
				return nil, ErrInvalid
			}
			cpus[i] = true
		}
	}
	return cpus, nil
}

func (l Limits) Check(q Request) error {
	if q.PidsLimit != 0 && !l.Pids {
		return errors.New("当前 DSM 未提供 pids 控制器，无法应用 pids_limit")
	}
	if q.CPUMilli != 0 && !l.Quota {
		return errors.New("当前 DSM 未提供 CPU 时间配额，无法应用 cpus。可用 cpuset 绑核或 cpu_shares 设置权重")
	}
	if q.CPUSet != "" {
		allowed, e := cpuList(l.CPUs)
		if e != nil {
			return errors.New("当前 DSM 未提供可用的 CPU 绑定范围")
		}
		requested, e := cpuList(q.CPUSet)
		if e != nil {
			return errors.New("CPU 编号重复、范围倒置或格式错误")
		}
		for n := range requested {
			if !allowed[n] {
				return fmt.Errorf("CPU %d 不可用，可用范围为 %s", n, l.CPUs)
			}
		}
	}
	return nil
}
