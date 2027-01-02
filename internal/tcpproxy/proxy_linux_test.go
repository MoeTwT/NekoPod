package tcpproxy

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRules(t *testing.T) {
	const endpoint = "http://192.0.2.1:3128|"
	for _, bad := range []string{"https://192.0.2.1:80|", "http://127.0.0.1:80|", "http://proxy.example:3128|", "http://192.0.2.1:0|", "http://[::1]:123|", endpoint + "0.0.0.0/0", endpoint + "192.0.2.3/24", endpoint + "example.org", endpoint + "--help", endpoint + strings.Repeat("192.0.2.1,", 32) + "192.0.2.1"} {
		if _, err := Parse(bad); err == nil {
			t.Fatal(bad)
		}
	}
	c, err := Parse(endpoint + "198.51.100.0/24,203.0.113.1")
	if err != nil {
		t.Fatal(err)
	}
	r := rules(c, 4321)
	for i, want := range []string{"-N NEKOPOD_TCP", "127.0.0.0/8 -j RETURN", "192.0.2.1 --dport 3128 -j RETURN", "198.51.100.0/24 -j RETURN", "203.0.113.1/32 -j RETURN", "DNAT --to-destination 127.0.0.1:4321", "-I OUTPUT 1 -p tcp -j NEKOPOD_TCP"} {
		if !strings.Contains(strings.Join(r[i], " "), want) {
			t.Fatal(r)
		}
	}
	if Hook(strings.NewReader(fmt.Sprintf(`{"pid":%d,"status":"created","annotations":{"%s":"%s"}}`, os.Getpid(), Annotation, endpoint))) == nil {
		t.Fatal("accepted own network namespace")
	}
}
func TestInstall(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0700); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []string{"[containers]\n", "[engine]\nhooks_dir=[]\n", "[engine]\n"} {
		if err := os.WriteFile("data/containers.conf", []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
		if (Install() == nil) != (cfg == "[engine]\n") {
			t.Fatal(cfg)
		}
	}
	if Install() != nil || !Installed() {
		t.Fatal("not installed")
	}
	data, _ := os.ReadFile("data/containers.conf")
	if bytes.Count(data, []byte("hooks_dir")) != 1 {
		t.Fatal("duplicate config")
	}
	if os.Remove("data/tcp-hooks/tcp.json") != nil || Installed() {
		t.Fatal("missing hook")
	}
}
func TestHandshake(t *testing.T) {
	dst := netip.MustParseAddrPort("203.0.113.5:443")
	for _, scheme := range []string{"http", "socks5", "socks5h"} {
		for _, ok := range []bool{true, false} {
			t.Run(fmt.Sprint(scheme, ok), func(t *testing.T) {
				a, b := net.Pipe()
				defer a.Close()
				a.SetDeadline(time.Now().Add(3 * time.Second))
				go func() {
					defer b.Close()
					if scheme == "http" {
						r := bufio.NewReader(b)
						for _, want := range []string{"CONNECT " + dst.String() + " HTTP/1.1\r\n", "Host: " + dst.String() + "\r\n", "\r\n"} {
							if line, _ := r.ReadString('\n'); line != want {
								t.Error("unexpected CONNECT")
								return
							}
						}
						if !ok {
							io.WriteString(b, "HTTP/1.1 407 Denied\r\n\r\n")
							return
						}
						io.WriteString(b, "HTTP/1.1 200 OK\r\n\r\nhello")
					} else {
						var buf [10]byte
						io.ReadFull(b, buf[:3])
						if !bytes.Equal(buf[:3], []byte{5, 1, 0}) {
							t.Error("invalid greeting")
							return
						}
						if !ok {
							b.Write([]byte{5, 255})
							return
						}
						b.Write([]byte{5, 0})
						io.ReadFull(b, buf[:])
						if !bytes.Equal(buf[:], []byte{5, 1, 0, 1, 203, 0, 113, 5, 1, 187}) {
							t.Error("unexpected SOCKS request")
							return
						}
						b.Write(append([]byte{5, 0, 0, 3, 1, 'x', 0, 1}, "hello"...))
					}
				}()
				r, err := handshake(a, Config{Scheme: scheme}, dst)
				if (err == nil) != ok {
					t.Fatal(err)
				}
				if ok {
					body, e := io.ReadAll(r)
					if e != nil || string(body) != "hello" {
						t.Fatal(string(body), e)
					}
				}
			})
		}
	}
}
