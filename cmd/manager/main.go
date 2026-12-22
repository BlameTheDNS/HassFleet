// Command manager runs the HassFleet manager: the dashboard and the control
// port that HassFleet connectors dial into.
//
// Environment:
//
//	HASSFLEET_DATA          data directory (default /data)
//	HASSFLEET_HTTP_ADDR     dashboard address (default :8080)
//	HASSFLEET_CONTROL_ADDR  connector control port (default :7443)
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // time zones where the system has none

	"github.com/BlameTheDNS/HassFleet/internal/manager"
)

var version = "dev"

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[hassfleet] ")
	data := flag.String("data", env("HASSFLEET_DATA", "/data"), "data directory")
	httpAddr := flag.String("http", env("HASSFLEET_HTTP_ADDR", ":8080"), "dashboard address")
	controlAddr := flag.String("control", env("HASSFLEET_CONTROL_ADDR", ":7443"), "connector control port address")
	flag.Parse()
	m, err := manager.New(manager.Config{
		DataDir:     *data,
		HTTPAddr:    *httpAddr,
		ControlAddr: *controlAddr,
		Version:     version,
	})
	if err != nil {
		log.Fatal(err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		m.Close()
		log.Print("stopped")
		os.Exit(0)
	}()
	log.Printf("HassFleet %s starting", version)
	log.Fatal(m.Run())
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
