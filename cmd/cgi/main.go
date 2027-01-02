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
func adminStatus(ctx context.Context) int {
	b, e := exec.CommandContext(ctx, "/usr/syno/synoman/webman/modules/authenticate.cgi").Output()
	u := strings.TrimSpace(string(b))
	if e != nil || u == "" || strings.ContainsAny(u, "\r\n\x00") {
		return http.StatusUnauthorized
	}
	b, e = exec.CommandContext(ctx, "/usr/bin/id", "-G", "--", u).Output()
	if e != nil {
		return http.StatusForbidden
	}
	for _, g := range strings.Fields(string(b)) {
		if g == "101" {
			return http.StatusOK
		}
	}
	return http.StatusForbidden
}
func valid(env func(string) string) bool {
	if env("REQUEST_METHOD") != "POST" || env("HTTP_HOST") == "" || env("HTTP_X_NEKOPOD") != "1" || env("CONTENT_TYPE") != "application/json" {
		return false
	}
	if env("HTTP_ORIGIN") == "https://"+env("HTTP_HOST") {
		return secure(env)
	}
	return directLAN(env, net.InterfaceAddrs)
}
func main() {
	fmt.Print("Content-Type: application/json\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\n")
	query := os.Getenv("QUERY_STRING")
	machine := query == "view=mcp"
	if !machine && query != "" && query != "view=grants" && query != "view=folders" {
		reject(400)
		return
	}
	if machine {
		if os.Getenv("REQUEST_METHOD") != "POST" || !secure(os.Getenv) || os.Getenv("HTTP_ORIGIN") != "" || os.Getenv("HTTP_COOKIE") != "" || os.Getenv("CONTENT_LENGTH") != "0" {
			reject(403)
			return
		}
	} else if !valid(os.Getenv) || os.Getenv("HTTP_X_NEKOPOD_TOKEN") != "" {
		reject(http.StatusMisdirectedRequest)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, e := os.Stat("/var/packages/NekoPod/var/active"); e != nil {
		reject(503)
		return
	}
	cl := http.Client{Timeout: 100 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", engine.Socket)
	}}}
	if machine {
		summary(&cl)
		return
	}
	if status := adminStatus(ctx); status != http.StatusOK {
		reject(status)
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
	if query == "view=grants" {
		grantAPI(b)
		return
	}
	endpoint := "http://local/"
	if query == "view=folders" {
		if !secure(os.Getenv) || os.Getenv("HTTP_ORIGIN") != "https://"+os.Getenv("HTTP_HOST") {
			reject(http.StatusMisdirectedRequest)
			return
		}
		endpoint += "folders"
	}
	res, e := cl.Post(endpoint, "application/json", bytes.NewReader(b))
	if e != nil {
		reject(503)
		return
	}
	defer res.Body.Close()
	fmt.Printf("Status: %s\r\n\r\n", res.Status)
	io.Copy(os.Stdout, res.Body)
}
