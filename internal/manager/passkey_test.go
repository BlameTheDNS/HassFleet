package manager

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"golang.org/x/crypto/bcrypt"
)

// softKey is a minimal software passkey (ES256, "none" attestation).
type softKey struct {
	priv   *ecdsa.PrivateKey
	id     []byte
	handle []byte
	count  uint32
}

var b64u = base64.RawURLEncoding

func newSoftKey(t *testing.T) *softKey {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &softKey{priv: priv, id: id}
}

func clientData(typ, challenge, origin string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": origin, "crossOrigin": false})
	return b
}

func authData(rpID string, flags byte, count uint32, attested []byte) []byte {
	h := sha256.Sum256([]byte(rpID))
	var c [4]byte
	binary.BigEndian.PutUint32(c[:], count)
	out := append(h[:], flags)
	out = append(out, c[:]...)
	return append(out, attested...)
}

func (k *softKey) register(t *testing.T, rpID, origin string, opts map[string]any) []byte {
	pk := opts["publicKey"].(map[string]any)
	k.handle, _ = b64u.DecodeString(pk["user"].(map[string]any)["id"].(string))
	x, y := k.priv.PublicKey.X.FillBytes(make([]byte, 32)), k.priv.PublicKey.Y.FillBytes(make([]byte, 32))
	cose, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
	attested := make([]byte, 16) // AAGUID
	var l [2]byte
	binary.BigEndian.PutUint16(l[:], uint16(len(k.id)))
	attested = append(append(append(attested, l[:]...), k.id...), cose...)
	ad := authData(rpID, 0x01|0x04|0x40, 0, attested) // user present, verified, attested data
	att, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": ad})
	body, _ := json.Marshal(map[string]any{
		"id": b64u.EncodeToString(k.id), "rawId": b64u.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64u.EncodeToString(clientData("webauthn.create", pk["challenge"].(string), origin)),
			"attestationObject": b64u.EncodeToString(att),
		},
	})
	return body
}

func (k *softKey) assert(t *testing.T, rpID, origin, challenge string, flags byte) []byte {
	k.count++
	ad := authData(rpID, flags, k.count, nil)
	cd := clientData("webauthn.get", challenge, origin)
	cdh := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), cdh[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"id": b64u.EncodeToString(k.id), "rawId": b64u.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64u.EncodeToString(cd),
			"authenticatorData": b64u.EncodeToString(ad),
			"signature":         b64u.EncodeToString(sig),
			"userHandle":        b64u.EncodeToString(k.handle),
		},
	})
	return body
}

func TestPasskeys(t *testing.T) {
	m := newTestManager(t)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	// A signed-in user with a password and an authenticator.
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw-123456789"), bcrypt.MinCost)
	secret := []byte("0123456789abcdefghij")
	u := newUser("admin", string(hash), "admin")
	u.TOTPSecret = m.store.seal(string(secret))
	_ = m.store.Update(func(d *Data) error { d.Users = append(d.Users, u); return nil })
	cookie := cookiePlain + "=" + m.sessions.create(u.ID, stateFull, "127.0.0.1")
	step := time.Now().Unix() / 30

	const rp, origin = "hf.example.test", "https://hf.example.test"
	call := func(method, path, host string, https bool, body []byte, cookie string) (*http.Response, map[string]any) {
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
		req.Host = host
		req.Header.Set("X-HassFleet", "1")
		req.Header.Set("Content-Type", "application/json")
		if https {
			req.Header.Set("X-Forwarded-Proto", "https")
		}
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}
	stepUp := func(s int64) []byte {
		b, _ := json.Marshal(map[string]string{"password": "pw-123456789", "code": totpAt(secret, s)})
		return b
	}

	// Plain HTTP on a LAN address: refused.
	if r, _ := call("POST", "/api/passkeys/begin", "192.168.1.20:8080", false, stepUp(step), cookie); r.StatusCode != 400 {
		t.Fatalf("passkey over plain http: %d", r.StatusCode)
	}
	// Without the right password and code: refused.
	bad, _ := json.Marshal(map[string]string{"password": "wrong", "code": totpAt(secret, step)})
	if r, _ := call("POST", "/api/passkeys/begin", rp, true, bad, cookie); r.StatusCode != 403 {
		t.Fatalf("passkey without step-up: %d", r.StatusCode)
	}

	key := newSoftKey(t)
	r, opts := call("POST", "/api/passkeys/begin", rp, true, stepUp(step), cookie)
	if r.StatusCode != 200 {
		t.Fatalf("register begin: %d %v", r.StatusCode, opts)
	}
	if sel := opts["publicKey"].(map[string]any)["authenticatorSelection"].(map[string]any); sel["userVerification"] != "required" || sel["residentKey"] != "required" {
		t.Fatalf("registration must require user verification and a discoverable key: %v", sel)
	}
	if r, out := call("POST", "/api/passkeys/finish?name=Laptop", rp, true, key.register(t, rp, origin, opts), cookie); r.StatusCode != 200 {
		t.Fatalf("register finish: %d %v", r.StatusCode, out)
	}

	login := func(host, orig string, flags byte) (*http.Response, []byte) {
		r, begin := call("POST", "/api/login/passkey/begin", host, true, nil, "")
		if r.StatusCode != 200 {
			t.Fatalf("login begin: %d %v", r.StatusCode, begin)
		}
		ch := begin["options"].(map[string]any)["publicKey"].(map[string]any)["challenge"].(string)
		body := key.assert(t, rp, orig, ch, flags)
		resp, _ := call("POST", "/api/login/passkey/finish?token="+begin["token"].(string), host, true, body, "")
		return resp, body
	}

	// Signed by the key but collected on another site: refused.
	if r, _ := login(rp, "https://evil.example.test", 0x05); r.StatusCode != 401 {
		t.Fatalf("assertion from another origin accepted: %d", r.StatusCode)
	}
	// Without user verification (no PIN/biometrics): refused.
	if r, _ := login(rp, origin, 0x01); r.StatusCode != 401 {
		t.Fatalf("assertion without user verification accepted: %d", r.StatusCode)
	}
	// The real thing works and gives a full session.
	r, body := login(rp, origin, 0x05)
	if r.StatusCode != 200 {
		t.Fatalf("passkey login: %d", r.StatusCode)
	}
	var session string
	for _, c := range r.Cookies() {
		if c.Value != "" {
			session = c.Name + "=" + c.Value
		}
	}
	if !strings.HasPrefix(session, cookieSecure+"=") {
		t.Fatalf("session over https must use the __Host- cookie: %q", session)
	}
	if r, _ := call("GET", "/api/instances", rp, true, nil, session); r.StatusCode != 200 {
		t.Fatalf("session after passkey login: %d", r.StatusCode)
	}
	// The same response cannot be replayed.
	r2, begin := call("POST", "/api/login/passkey/begin", rp, true, nil, "")
	_ = r2
	if r, _ := call("POST", "/api/login/passkey/finish?token="+begin["token"].(string), rp, true, body, ""); r.StatusCode != 401 {
		t.Fatalf("replayed assertion accepted: %d", r.StatusCode)
	}

	// Removing it needs the password and a fresh code.
	var id string
	m.store.View(func(d *Data) { id = d.userByID(u.ID).Passkeys[0].ID })
	if r, _ := call("DELETE", "/api/passkeys/"+id, rp, true, stepUp(step+1), cookie); r.StatusCode != 200 {
		t.Fatalf("delete passkey: %d", r.StatusCode)
	}
	m.store.View(func(d *Data) {
		if len(d.userByID(u.ID).Passkeys) != 0 {
			t.Fatal("passkey not removed")
		}
	})
}
