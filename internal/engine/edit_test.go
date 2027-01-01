package engine

import (
	"slices"
	"strings"
	"testing"
)

func TestDecodeCreate(t *testing.T) {
	image := strings.Repeat("a", 64)
	for _, s := range []Request{
		{Action: "create", Target: "sample", Image: image, Network: "nekopod", HostPort: 8020, Port: 80, Loopback: true, CPUSet: "0-2", CPUMilli: 1250, CPUShares: 256, Memory: 128, PidsLimit: 64, Volume: "content", Mount: "/data", ReadOnly: true, Shares: []ShareMount{{"/volume1/media", "/mnt/media", true}}, Env: []string{"A=first=second"}, Command: []string{"--env", "B=cli"}},
		{Action: "create", Target: "sample", Image: image, Pod: strings.Repeat("b", 64)},
		{Action: "create", Target: "sample", Image: image, Network: "localnet", HostPort: 8081, Port: 8080},
	} {
		args, e := s.Args()
		if e != nil {
			t.Fatal(e)
		}
		for _, variant := range [][]string{args, append([]string{"create"}, args[2:]...)} {
			argv := append([]string{"podman"}, variant...)
			decoded, e := DecodeCreate(argv)
			if e != nil {
				t.Fatal(e)
			}
			again, e := decoded.Args()
			if e != nil || !slices.Equal(again, args) {
				t.Fatal("lossy decode")
			}
		}
		for i := range args[:len(args)-len(s.Command)] {
			if _, e := DecodeCreate(append([]string{"podman"}, args[:i]...)); e == nil {
				t.Fatal("accepted truncation", i)
			}
		}
		for _, opt := range [][]string{{"--privileged"}, {"--network", "host"}, {"--mount", "type=bind,src=/,dst=/data"}, {"-v", "/etc:/app"}, {"--label", "other=true"}, {"--env", "--privileged"}, {"--cpus=1.2"}} {
			argv := append([]string{"podman"}, args[:7]...)
			argv = append(argv, opt...)
			if _, e := DecodeCreate(append(argv, args[7:]...)); e == nil {
				t.Fatal("accepted extra arguments", opt)
			}
		}
	}
}
