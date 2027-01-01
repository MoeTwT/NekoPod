package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func reject(code int) { fmt.Printf("Status: %d %s\r\n\r\n{}", code, http.StatusText(code)) }
func authorized(ctx context.Context) bool {
	b, e := exec.CommandContext(ctx, "/usr/syno/synoman/webman/modules/authenticate.cgi").Output()
	u := strings.TrimSpace(string(b))
	if e != nil || u == "" || strings.ContainsAny(u, "\r\n\x00") {
		return false
	}
	b, e = exec.CommandContext(ctx, "/usr/bin/id", "-G", "--", u).Output()
	if e != nil {
		return false
	}
	for _, g := range strings.Fields(string(b)) {
		if g == "101" {
			return true
		}
	}
	return false
}
func valid(env func(string) string) bool {
	return env("REQUEST_METHOD") == "POST" && (env("HTTPS") == "on" || env("REQUEST_SCHEME") == "https") && env("HTTP_HOST") != "" && env("HTTP_ORIGIN") == "https://"+env("HTTP_HOST") && env("HTTP_X_NEKOPOD") == "1" && env("CONTENT_TYPE") == "application/json"
}
func main() {
	fmt.Print("Content-Type: application/json\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\n")
	if !valid(os.Getenv) {
		reject(403)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, e := os.Stat("/var/packages/NekoPod/var/active"); e != nil {
		reject(503)
		return
	}
	if !authorized(ctx) {
		reject(401)
		return
	}
	length, e := strconv.Atoi(os.Getenv("CONTENT_LENGTH"))
	if e != nil || length < 1 || length > engine.MaxBody {
		reject(400)
		return
	}
	b := make([]byte, length)
	if _, e = io.ReadFull(os.Stdin, b); e != nil {
		reject(400)
		return
	}
	cl := http.Client{Timeout: 100 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", engine.Socket)
	}}}
	res, e := cl.Post("http://local/", "application/json", bytes.NewReader(b))
	if e != nil {
		reject(503)
		return
	}
	defer res.Body.Close()
	fmt.Printf("Status: %s\r\n\r\n", res.Status)
	io.Copy(os.Stdout, res.Body)
}
