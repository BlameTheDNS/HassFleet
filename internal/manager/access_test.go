package manager

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestUsersGroupsAndRights(t *testing.T) {
	m := newTestManager(t)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	call := func(method, path, cookie string, body any) (int, map[string]any, []any) {
		t.Helper()
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		req.Header.Set("X-HassFleet", "1")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		var obj map[string]any
		var arr []any
		if json.Unmarshal(raw, &obj) != nil {
			_ = json.Unmarshal(raw, &arr)
		}
		for _, c := range resp.Cookies() {
			if c.Value != "" {
				lastCookie = c.Name + "=" + c.Value
			}
		}
		return resp.StatusCode, obj, arr
	}

	// An admin with a known password and authenticator, for step-up.
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin-pass-123"), bcrypt.MinCost)
	secret := []byte("abcdefghij0123456789")
	admin := newUser("admin", string(hash), "admin")
	admin.TOTPSecret = m.store.seal(string(secret))
	_ = m.store.Update(func(d *Data) error { d.Users = append(d.Users, admin); d.SetupDone = true; return nil })
	adm := cookiePlain + "=" + m.sessions.create(admin.ID, stateFull, "127.0.0.1")
	step := time.Now().Unix() / 30

	// Two groups, three instances.
	_, fam, _ := call("POST", "/api/groups", adm, map[string]string{"name": "Family"})
	_, cust, _ := call("POST", "/api/groups", adm, map[string]string{"name": "Customers"})
	famID, custID := fam["id"].(string), cust["id"].(string)
	add := func(name, group string) string {
		code, out, _ := call("POST", "/api/instances", adm, map[string]string{"name": name, "mode": "app", "group": group})
		if code != 200 {
			t.Fatalf("add %s: %d %v", name, code, out)
		}
		return out["id"].(string)
	}
	parents, holiday, shop := add("Parents", famID), add("Holiday house", famID), add("Shop", custID)
	if code, _, _ := call("POST", "/api/groups", adm, map[string]string{"name": "family"}); code != 400 {
		t.Fatalf("duplicate group name accepted: %d", code)
	}

	// Invite a user: update rights on Family, view on the Shop only.
	code, inv, _ := call("POST", "/api/invites", adm, map[string]any{"role": "user", "access": []Grant{
		{Group: famID, Level: "update"}, {Instance: shop, Level: "view"},
	}})
	if code != 200 {
		t.Fatalf("invite: %d %v", code, inv)
	}
	token := inv["token"].(string)
	// Inviting an admin needs the password and a code again.
	if code, _, _ := call("POST", "/api/invites", adm, map[string]any{"role": "admin"}); code != 403 {
		t.Fatalf("admin invite without step-up: %d", code)
	}
	if code, _, _ := call("POST", "/api/invite/check", "", map[string]string{"token": "nope"}); code != 404 {
		t.Fatalf("bad invite token: %d", code)
	}
	if code, out, _ := call("POST", "/api/invite/check", "", map[string]string{"token": token}); code != 200 || out["kind"] != "new" {
		t.Fatalf("invite check: %d %v", code, out)
	}
	if code, _, _ := call("POST", "/api/invite/accept", "", map[string]string{"token": token, "username": "Admin", "password": "julia-pass-123"}); code != 400 {
		t.Fatalf("taken username accepted: %d", code)
	}
	lastCookie = ""
	if code, out, _ := call("POST", "/api/invite/accept", "", map[string]string{"token": token, "username": "julia", "password": "julia-pass-123"}); code != 200 || out["next"] != "enroll" {
		t.Fatalf("accept: %d %v", code, out)
	}
	pending := lastCookie
	// The new account must set up two-factor before it can do anything.
	if code, _, _ := call("GET", "/api/instances", pending, nil); code != 401 {
		t.Fatalf("access before 2FA: %d", code)
	}
	// The link works once.
	if code, _, _ := call("POST", "/api/invite/accept", "", map[string]string{"token": token, "username": "julia2", "password": "julia-pass-123"}); code != 404 {
		t.Fatalf("invite reused: %d", code)
	}
	var julia *User
	m.store.View(func(d *Data) { julia = d.userByName("julia") })
	jul := cookiePlain + "=" + m.sessions.create(julia.ID, stateFull, "127.0.0.1")

	// Julia sees the Family instances and the Shop, with her level.
	_, _, list := call("GET", "/api/instances", jul, nil)
	levels := map[string]string{}
	for _, x := range list {
		v := x.(map[string]any)
		levels[v["id"].(string)] = v["access"].(string)
	}
	if len(levels) != 3 || levels[parents] != "update" || levels[holiday] != "update" || levels[shop] != "view" {
		t.Fatalf("julia's instances: %v", levels)
	}
	// Update-only: she may check, but not rename, re-key or remove.
	if code, _, _ := call("POST", "/api/instances/"+parents+"/refresh", jul, nil); code != 200 {
		t.Fatalf("check now with update rights: %d", code)
	}
	if code, _, _ := call("PATCH", "/api/instances/"+parents, jul, map[string]string{"name": "Mine"}); code != 403 {
		t.Fatalf("rename with update rights: %d", code)
	}
	if code, _, _ := call("POST", "/api/instances/"+parents+"/key", jul, nil); code != 403 {
		t.Fatalf("new key with update rights: %d", code)
	}
	if code, _, _ := call("DELETE", "/api/instances/"+parents, jul, nil); code != 403 {
		t.Fatalf("delete with update rights: %d", code)
	}
	// View only: no updates on the Shop.
	if code, _, _ := call("POST", "/api/instances/"+shop+"/install", jul, map[string]any{"entity_ids": []string{"update.x"}}); code != 403 {
		t.Fatalf("install with view rights: %d", code)
	}
	// Admin pages and other people's things are off limits.
	for _, p := range []string{"/api/users"} {
		if code, _, _ := call("GET", p, jul, nil); code != 403 {
			t.Fatalf("GET %s as user: %d", p, code)
		}
	}
	if code, _, _ := call("POST", "/api/groups", jul, map[string]string{"name": "Mine"}); code != 403 {
		t.Fatalf("create group as user: %d", code)
	}
	if code, _, _ := call("POST", "/api/instances", jul, map[string]string{"name": "Sneaky", "mode": "app", "group": famID}); code != 403 {
		t.Fatalf("add instance without manage: %d", code)
	}
	if code, out, _ := call("GET", "/api/settings", jul, nil); code != 200 || out["public_address"] != nil {
		t.Fatalf("settings as user leak admin data: %d %v", code, out)
	}

	// Manage on Customers: may add there, rename there, but not move groups.
	code, _, _ = call("PATCH", "/api/users/"+julia.ID, adm, map[string]any{"role": "user", "access": []Grant{
		{Group: famID, Level: "update"}, {Group: custID, Level: "manage"},
	}})
	if code != 200 {
		t.Fatalf("change rights: %d", code)
	}
	if code, out, _ := call("POST", "/api/instances", jul, map[string]string{"name": "Shop 2", "mode": "app", "group": custID}); code != 200 {
		t.Fatalf("add instance to managed group: %d %v", code, out)
	}
	if code, _, _ := call("PATCH", "/api/instances/"+shop, jul, map[string]string{"name": "Main shop"}); code != 200 {
		t.Fatalf("rename with manage: %d", code)
	}
	// The address to open Home Assistant, set by someone who manages it.
	if code, _, _ := call("PATCH", "/api/instances/"+shop, jul, map[string]string{"open_url": "javascript:alert(1)"}); code != 400 {
		t.Fatalf("open_url accepts a non-web address: %d", code)
	}
	if code, _, _ := call("PATCH", "/api/instances/"+shop, jul, map[string]string{"open_url": "https://shop.example.nl:8123/"}); code != 200 {
		t.Fatalf("set open_url: %d", code)
	}
	if code, out, _ := call("GET", "/api/instances/"+shop, jul, nil); code != 200 || out["open_url"] != "https://shop.example.nl:8123" {
		t.Fatalf("open_url not shown: %d %v", code, out["open_url"])
	}
	if code, _, _ := call("PATCH", "/api/instances/"+shop, jul, map[string]string{"group": famID}); code != 403 {
		t.Fatalf("move group as user: %d", code)
	}
	// Moving the Shop out of Customers takes it away from her.
	if code, _, _ := call("PATCH", "/api/instances/"+shop, adm, map[string]string{"group": ""}); code != 200 {
		t.Fatalf("move as admin: %d", code)
	}
	if code, _, _ := call("GET", "/api/instances/"+shop, jul, nil); code != 404 {
		t.Fatalf("instance outside her rights is visible: %d", code)
	}

	// Activity: she sees her instances, not admin-only events.
	_, _, events := call("GET", "/api/events", jul, nil)
	for _, x := range events {
		e := x.(map[string]any)
		if e["instance_id"] == shop || (e["instance"] == nil && e["user"] == "admin") {
			t.Fatalf("event leaked to user: %v", e)
		}
	}

	// Becoming admin needs step-up; the last admin cannot be demoted.
	if code, _, _ := call("PATCH", "/api/users/"+julia.ID, adm, map[string]any{"role": "admin"}); code != 403 {
		t.Fatalf("promote without step-up: %d", code)
	}
	if code, _, _ := call("PATCH", "/api/users/"+admin.ID, adm, map[string]any{"role": "user"}); code != 400 {
		t.Fatalf("demote self/last admin: %d", code)
	}
	if code, _, _ := call("DELETE", "/api/users/"+admin.ID, adm, nil); code != 400 {
		t.Fatalf("delete self: %d", code)
	}

	// A reset link clears password and two-factor, and logs her out.
	code, rs, _ := call("POST", "/api/users/"+julia.ID+"/reset", adm, map[string]string{"password": "admin-pass-123", "code": totpAt(secret, step)})
	if code != 200 {
		t.Fatalf("reset link: %d %v", code, rs)
	}
	if code, out, _ := call("POST", "/api/invite/check", "", map[string]string{"token": rs["token"].(string)}); code != 200 || out["kind"] != "reset" || out["username"] != "julia" {
		t.Fatalf("reset check: %d %v", code, out)
	}
	if code, _, _ := call("POST", "/api/invite/accept", "", map[string]string{"token": rs["token"].(string), "password": "julia-new-pass-1"}); code != 200 {
		t.Fatalf("reset accept: %d", code)
	}
	if code, _, _ := call("GET", "/api/instances", jul, nil); code != 401 {
		t.Fatalf("old session still works after reset: %d", code)
	}
	m.store.View(func(d *Data) {
		u := d.userByID(julia.ID)
		if u.TOTPSecret != "" || len(u.Access) != 2 {
			t.Fatalf("reset should clear 2FA and keep rights: %+v", u)
		}
	})

	// Removing a group ungroups its instances and drops rights on it.
	if code, _, _ := call("DELETE", "/api/groups/"+famID, adm, nil); code != 200 {
		t.Fatalf("delete group: %d", code)
	}
	m.store.View(func(d *Data) {
		if d.instance(parents).Group != "" || len(d.userByID(julia.ID).Access) != 1 {
			t.Fatal("group removal left references behind")
		}
	})

	// Removing her ends her sessions.
	jul2 := cookiePlain + "=" + m.sessions.create(julia.ID, stateFull, "127.0.0.1")
	if code, _, _ := call("DELETE", "/api/users/"+julia.ID, adm, nil); code != 200 {
		t.Fatalf("delete user: %d", code)
	}
	if code, _, _ := call("GET", "/api/instances", jul2, nil); code != 401 {
		t.Fatalf("removed user's session works: %d", code)
	}
}

var lastCookie string
