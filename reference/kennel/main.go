// Command kennel is the reference implementation of the Kennel API. It is
// used to prove the hidden tests match the spec and to calibrate benchmark
// limits. It is never shown to an agent.
//
// One binary serves every 1.x version; KENNEL_VERSION picks the behaviour.
//
//	KENNEL_VERSION=1.1.1 PORT=8080 go run ./reference/kennel
package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type version [3]int

func parseVersion(s string) version {
	var v version
	for i, p := range strings.SplitN(s, ".", 3) {
		v[i], _ = strconv.Atoi(p)
	}
	return v
}

func (v version) atLeast(s string) bool {
	o := parseVersion(s)
	for i := range v {
		if v[i] != o[i] {
			return v[i] > o[i]
		}
	}
	return true
}

func main() {
	ver := os.Getenv("KENNEL_VERSION")
	if ver == "" {
		ver = "1.1.1"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	s := newServer(parseVersion(ver))
	log.Printf("kennel reference %s listening on :%s", ver, port)
	log.Fatal(http.ListenAndServe(":"+port, s.routes()))
}
