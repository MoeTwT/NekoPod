package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type vmInfo struct {
	Installed, KVM, Running bool
	FailedPorts             []int
}
type session struct {
	ports  portSet
	failed map[int]bool
	cmd    *exec.Cmd
	in     io.WriteCloser
	frames chan []byte
	done   chan struct{}
}

var vm struct {
	sync.Mutex
	current *session
}

const diskPath = "data/enhanced.raw"
const resumePath = "data/enhanced.resume"

func detect() vmInfo {
	var info vmInfo
	info.Installed = true
	for _, part := range []string{"bin/ld-musl-x86_64.so.1", "bin/qemu-system-x86_64", "linux", "initrd.gz", "bios/bios-256k.bin"} {
		if f, e := os.Stat(filepath.Join("enhanced", part)); e != nil || !f.Mode().IsRegular() {
			info.Installed = false
			break
		}
	}
	if f, e := os.OpenFile("/dev/kvm", os.O_RDWR, 0); e == nil {
		f.Close()
		info.KVM = true
	}
	if vm.current != nil {
		select {
		case <-vm.current.done:
			vm.current = nil
		default:
			info.Running = true
			for port := range vm.current.failed {
				info.FailedPorts = append(info.FailedPorts, port)
			}
		}
	}
	return info
}

func dispatch(ctx context.Context, q engine.Request) (any, error) {
	switch q.Mode {
	case "", "native":
		return local(ctx, q)
	case "enhanced":
		if q.Action != "status" && q.Action != "vm-start" && q.Action != "vm-stop" {
			if _, e := q.Args(); e != nil {
				return nil, e
			}
		}
		vm.Lock()
		defer vm.Unlock()
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		// Finish an accepted request even if the browser is closed mid-operation.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
		defer cancel()
		info := detect()
		if q.Action == "vm-start" {
			if e := boot(ctx, info); e != nil {
				return nil, e
			}
			return detect(), nil
		}
		if !info.Running {
			if q.Action == "status" || q.Action == "vm-stop" {
				return map[string]any{"VM": info}, nil
			}
			return nil, errors.New("增强引擎未运行")
		}
		v, e := vm.current.request(ctx, q)
		if e != nil {
			return nil, e
		}
		if q.Action == "vm-stop" {
			if err := waitShutdown(ctx); err != nil {
				return nil, err
			}
			return detect(), nil
		}
		if q.Action == "status" {
			var s engine.Snapshot
			if err := json.Unmarshal(v, &s); err != nil {
				return nil, err
			}
			for i := range s.Containers {
				for j, p := range s.Containers[i].Ports {
					for _, m := range vm.current.ports {
						if m.Port == p.HostPort {
							s.Containers[i].Ports[j].HostIP = m.address()
						}
					}
				}
			}
			return struct {
				engine.Snapshot
				VM vmInfo
			}{s, info}, nil
		}
		var result string
		if err := json.Unmarshal(v, &result); err != nil {
			return nil, err
		}
		return result, nil
	default:
		return nil, engine.ErrInvalid
	}
}

func boot(ctx context.Context, info vmInfo) error {
	if info.Running {
		return nil
	}
	if !info.Installed {
		return errors.New("请先安装匹配版本的增强引擎")
	}
	if !info.KVM {
		return errors.New("当前设备无法使用 KVM")
	}
	ports, e := readPorts()
	if e != nil {
		return e
	}
	kernelArgs := "console=ttyS0 panic=2 quiet"
	disk := diskPath
	if _, err := os.Lstat(diskPath); os.IsNotExist(err) {
		if len(ports) > 0 {
			return errors.New("增强数据盘缺失，已停止初始化")
		}
		f, err := os.CreateTemp("data", "new-*.raw")
		if err != nil {
			return err
		}
		disk = f.Name()
		defer os.Remove(disk)
		err = f.Truncate(8 << 30)
		f.Close()
		if err != nil {
			os.Remove(disk)
			return err
		}
		kernelArgs += " np.fresh=1"
	} else if err != nil {
		return err
	} else if st, e := os.Lstat(diskPath); e != nil || !st.Mode().IsRegular() || st.Size() != 8<<30 {
		return errors.New("增强数据盘异常，已保留原文件")
	}
	args := []string{"--library-path", "enhanced/lib", "enhanced/bin/qemu-system-x86_64",
		"-L", "enhanced/bios", "-machine", "q35,accel=kvm", "-cpu", "host", "-smp", "2", "-m", "1024",
		"-no-user-config", "-nodefaults", "-display", "none", "-no-reboot",
		"-serial", "file:data/enhanced-boot.log", "-qmp", "unix:" + monitor + ",server=on,wait=off",
		"-chardev", "stdio,id=api,signal=off", "-device", "virtio-serial-pci",
		"-device", "virtserialport,chardev=api,name=org.nekopod.api",
		"-kernel", "enhanced/linux", "-initrd", "enhanced/initrd.gz", "-append", kernelArgs,
		"-drive", "file=" + disk + ",if=virtio,format=raw",
		"-netdev", "user,id=nat", "-device", "virtio-net-pci,netdev=nat,romfile="}
	if os.Geteuid() == 0 {
		args = append(args, "-run-with", "user=65534:65534")
	}
	cmd := exec.Command("./enhanced/bin/ld-musl-x86_64.so.1", args...)
	cmd.Env = []string{"LANG=C", "HOME=/nonexistent"}
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	s := &session{cmd: cmd, in: in, frames: make(chan []byte, 1), done: make(chan struct{}), ports: ports, failed: map[int]bool{}}
	vm.current = s
	go func() {
		scan := bufio.NewScanner(out)
		scan.Buffer(make([]byte, 4096), 12<<20)
		for scan.Scan() {
			select {
			case s.frames <- []byte(scan.Text()):
			default:
				in.Close()
				out.Close()
			}
		}
		close(s.frames)
		_ = cmd.Wait()
		close(s.done)
	}()
	select {
	case b := <-s.frames:
		if string(b) == hello {
			if disk != diskPath {
				if err := os.Link(disk, diskPath); err != nil {
					s.abort()
					return err
				}
			}
			for _, m := range ports {
				if err := m.apply(true); err != nil {
					s.failed[m.Port] = true
				}
			}
			return nil
		}
	case <-ctx.Done():
	case <-time.After(55 * time.Second):
	}
	s.abort()
	return errors.New("增强引擎启动失败，请检查 KVM 和本机启动日志")
}

// Only used on a failed boot or a broken control channel.
func (s *session) abort() {
	s.in.Close()
	if s.cmd != nil {
		_ = s.cmd.Process.Kill()
	}
}
func (s *session) exchange(ctx context.Context, q engine.Request) (json.RawMessage, error) {
	if e := json.NewEncoder(s.in).Encode(q); e != nil {
		return nil, e
	}
	select {
	case raw := <-s.frames:
		var r reply
		if json.Unmarshal(raw, &r) != nil {
			return nil, errors.New("增强引擎连接中断")
		}
		if r.Error != "" {
			return nil, errors.New(r.Error)
		}
		return r.Result, nil
	case <-ctx.Done():
		// Do not allow a late response to satisfy the next request.
		s.abort()
		return nil, ctx.Err()
	}
}
func waitShutdown(ctx context.Context) error {
	select {
	case <-vm.current.done:
		vm.current = nil
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(12 * time.Second):
		return fmt.Errorf("等待增强引擎关机超时")
	}
}
func vmLifecycle(ctx context.Context, stop bool) error {
	vm.Lock()
	defer vm.Unlock()
	info := detect()
	if stop {
		if !info.Running {
			return nil
		}
		if e := os.WriteFile(resumePath, []byte("1"), 0600); e != nil {
			return e
		}
		if _, e := vm.current.exchange(ctx, engine.Request{Mode: "enhanced", Action: "vm-stop"}); e != nil {
			return e
		}
		return waitShutdown(ctx)
	}
	if _, e := os.Stat(resumePath); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	if e := boot(ctx, info); e != nil {
		return e
	}
	return os.Remove(resumePath)
}
