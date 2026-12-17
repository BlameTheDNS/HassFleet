package manager

// Looking for new versions on demand. Home Assistant only learns about new
// app versions when the app store is reloaded, which the Supervisor does on
// its own schedule. Refreshing the update entities makes Home Assistant
// reload it; "Check now" and the automatic check below ask for that.

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

// errOldConnector is returned when the connector predates the check.
var errOldConnector = errors.New("this connector cannot reload the app store yet; update it to 0.6.0 once (in Home Assistant, open the app store and choose ⋮ › Check for updates) and HassFleet does it from then on")

// Connectors 0.6.0 to 0.7.0 first asked the Supervisor through Home
// Assistant, which the Supervisor no longer allows an app; they stop there.
// Connectors 0.7.1 and 0.7.2 go on and report oldNotAdmin, which means the
// check did run.
var errStoreRefused = errors.New("this connector stops before Home Assistant looks for new versions; update it to 0.7.3 (in Home Assistant, open the app store and choose ⋮ › Check for updates)")

const oldNotAdmin = "the app store was not reloaded: the token belongs to a user who is not an administrator. New Home Assistant versions still show up within a minute; new app versions can take a few hours. Use an administrator's token to reload the app store too"

// checkUpdates asks the instance to look for new versions now.
func (m *Manager) checkUpdates(id string) error {
	in, _, ok := m.findInstance(id)
	if !ok {
		return errors.New("unknown instance")
	}
	if in.Mode == "direct" {
		c, err := m.directClient(in)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
		defer cancel()
		return c.CheckUpdates(ctx)
	}
	// call returns the connector's refusal both as resp.Error and as err.
	resp, err := m.call(id, proto.Request{Op: proto.OpCheckUpdates}, 110*time.Second)
	if resp != nil && !resp.OK {
		switch {
		case resp.Error == "operation not allowed":
			return errOldConnector
		case resp.Error == oldNotAdmin:
			return nil
		case strings.HasPrefix(resp.Error, "reload the app store: unauthorized"):
			return errStoreRefused
		}
	}
	return err
}

// refreshSoon reads the status again a little later: Home Assistant updates
// its update entities a few seconds after a store reload.
func (m *Manager) refreshSoon(id string) {
	go func() {
		for _, d := range []time.Duration{15 * time.Second, 45 * time.Second} {
			time.Sleep(d)
			m.refresh(id)
		}
	}()
}

// connectorBehind tells whether an app connector runs an older version than
// this manager while Home Assistant does not offer that version yet. Then
// the app store is probably stale.
func connectorBehind(mode, connector, manager string, st *ha.Status) bool {
	if mode != "app" || st == nil || !semverLess(connector, manager) {
		return false
	}
	for _, u := range st.Updates {
		if strings.Contains(u.EntityID, "hassfleet_connector") && !semverLess(u.Latest, manager) {
			return false
		}
	}
	return true
}

const autoCheckEvery = 6 * time.Hour

// autoCheck reloads the app store of an instance whose connector is behind,
// at most every few hours.
func (m *Manager) autoCheck(id, name string) {
	err := m.checkUpdates(id)
	if err != nil {
		if !errors.Is(err, errOldConnector) {
			log.Printf("check for updates on %s: %v", name, err)
		}
		return
	}
	m.refreshSoon(id)
}

// semverLess compares "1.2.3" versions; anything else is never less.
func semverLess(a, b string) bool {
	pa, oka := semver(a)
	pb, okb := semver(b)
	if !oka || !okb {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// skip hides the current version of updates on the instance.
func (m *Manager) skip(in Instance, entityIDs []string) error {
	if len(entityIDs) == 0 || len(entityIDs) > 100 {
		return errors.New("select the updates to skip")
	}
	if in.Mode == "direct" {
		c, err := m.directClient(in)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return c.Skip(ctx, entityIDs)
	}
	resp, err := m.call(in.ID, proto.Request{Op: proto.OpSkip, EntityIDs: entityIDs}, 40*time.Second)
	if resp != nil && resp.Error == "operation not allowed" {
		return errors.New("update the HassFleet Connector on this instance to 0.7.0 to skip updates from here")
	}
	return err
}
