// Command probe is an inert image fixture for testing the target kernel.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	switch {
	case len(os.Args) == 2 && os.Args[1] == "serve":
		http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "nekopod-ok") })
		if err := http.ListenAndServe(":8080", nil); err != nil {
			panic(err)
		}
	case len(os.Args) == 3 && os.Args[1] == "get":
		c := http.Client{Timeout: 5 * time.Second}
		r, e := c.Get(os.Args[2])
		if e != nil {
			panic(e)
		}
		defer r.Body.Close()
		io.CopyN(os.Stdout, r.Body, 64)
	case len(os.Args) == 2 && os.Args[1] == "volume":
		if err := os.WriteFile("/data/probe", []byte("nekopod-volume"), 0600); err != nil {
			panic(err)
		}
	default:
		fmt.Println("nekopod-ok")
		for _, f := range []string{"/proc/self/cgroup", "/proc/self/status", "/data/probe"} {
			if b, e := os.ReadFile(f); e == nil {
				fmt.Printf("%s\n", b)
			}
		}
	}
}
