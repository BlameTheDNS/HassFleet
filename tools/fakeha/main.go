// Command fakeha serves a fake Home Assistant for trying HassFleet locally.
// Its token is "test-token".
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8123", "listen address")
	flag.Parse()
	log.Printf("fake Home Assistant on http://%s (token %q)", *addr, hatest.Token)
	log.Fatal(http.ListenAndServe(*addr, hatest.NewFake()))
}
