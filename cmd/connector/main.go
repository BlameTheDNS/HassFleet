// Command connector runs next to one Home Assistant instance and dials out
// to the HassFleet manager, so the instance needs no port forwarding.
//
// As a Home Assistant app it reads /data/options.json and uses the
// Supervisor token. As a plain container it reads environment variables:
//
//	HASSFLEET_KEY  connection key from the manager's Add instance wizard
//	HA_URL         Home Assistant URL, e.g. http://192.168.1.10:8123
//	HA_TOKEN       long-lived access token of an admin user
//	HASSFLEET_BACKUP_COPIES  "true" lets HassFleet keep copies of backups
//	HASSFLEET_ALLOW_OPENING  "true" lets people open this Home Assistant
//	                         through HassFleet
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
)

var version = "dev"

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[hassfleet-connector] ")
	log.Printf("version %s", version)

	dataDir := os.Getenv("HASSFLEET_DATA")
	if dataDir == "" {
		dataDir = "/data"
	}
	keyText := os.Getenv("HASSFLEET_KEY")
	copies := os.Getenv("HASSFLEET_BACKUP_COPIES") == "true"
	opening := os.Getenv("HASSFLEET_ALLOW_OPENING") == "true"
	if raw, err := os.ReadFile(filepath.Join(dataDir, "options.json")); err == nil {
		var opts struct {
			ConnectionKey string `json:"connection_key"`
			BackupCopies  *bool  `json:"backup_copies"`
			AllowOpening  *bool  `json:"allow_opening"`
		}
		if json.Unmarshal(raw, &opts) == nil {
			if opts.ConnectionKey != "" {
				keyText = opts.ConnectionKey
			}
			if opts.BackupCopies != nil {
				copies = *opts.BackupCopies
			}
			if opts.AllowOpening != nil {
				opening = *opts.AllowOpening
			}
		}
	}
	if keyText == "" {
		log.Fatal("no connection key: paste the key from HassFleet's Add instance wizard into the app configuration (or set HASSFLEET_KEY)")
	}
	key, err := enroll.Decode(keyText)
	if err != nil {
		log.Fatal(err)
	}

	c := &connector.Connector{Key: key, Version: version, StatePath: filepath.Join(dataDir, "hassfleet-state.json"), AllowBackupCopies: copies, AllowOpening: opening}
	if copies {
		log.Printf("HassFleet may keep copies of backups")
	}
	if opening {
		log.Printf("people may open this Home Assistant through HassFleet")
	}
	if tok := os.Getenv("SUPERVISOR_TOKEN"); tok != "" {
		c.Mode = "app"
		c.Client = ha.New("http://supervisor/core", tok)
		c.Client.SupervisorURL = "http://supervisor"
	} else {
		url, tok := os.Getenv("HA_URL"), os.Getenv("HA_TOKEN")
		if url == "" || tok == "" {
			log.Fatal("HA_URL and HA_TOKEN are required outside a Home Assistant app")
		}
		c.Mode = "docker"
		c.Client = ha.New(url, tok)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	check, cancel := context.WithTimeout(ctx, 20*time.Second)
	if v, err := c.Client.Check(check); err != nil {
		log.Printf("warning: cannot reach Home Assistant yet: %v", err)
	} else {
		log.Printf("Home Assistant %s reachable", v)
	}
	cancel()

	if err := c.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
