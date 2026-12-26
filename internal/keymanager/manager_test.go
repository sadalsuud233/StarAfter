package keymanager

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"starafter/internal/operator"
	"starafter/internal/update"
	"strings"
	"testing"
	"time"
)

func TestPolicyLifecycleAndAlerts(t *testing.T) {
	root, _, _ := ed25519.GenerateKey(nil)
	enc := base64.StdEncoding.EncodeToString
	file := filepath.Join(t.TempDir(), "publisher.pub")
	issue := func() string {
		pub, _, _ := ed25519.GenerateKey(nil)
		if err := os.WriteFile(file, []byte(enc(pub)), 0600); err != nil {
			t.Fatal(err)
		}
		return enc(pub)
	}
	first := issue()
	s := &operator.Session{ID: "authorize", Values: map[string]string{"pub": file, "days": "180"}}
	p, e := policy(s, update.Trust{}, enc(root))
	if e != nil || p.Publisher != first || p.Epoch != 1 || Alert(update.Trust{Policy: p}, time.Now()) != 0 {
		t.Fatal(p, e)
	}
	for _, days := range []int{30, 14, 7, 1, 0} {
		now := time.Unix(p.Until-int64(days)*86400, 0)
		want := days
		if want == 0 {
			want = -1
		}
		if got := Alert(update.Trust{Policy: p}, now); got != want {
			t.Fatal(days, got)
		}
	}
	for _, bad := range []string{"0", "-1", "731", "1e2"} {
		s.Values["days"] = bad
		if _, err := policy(s, update.Trust{Policy: p}, enc(root)); err == nil {
			t.Fatal(bad)
		}
	}
	s.Values["days"] = "365"
	p, e = policy(s, update.Trust{Policy: p}, enc(root))
	if e != nil || p.Epoch != 2 || p.Publisher != first {
		t.Fatal("renew")
	}
	s.ID = "revoke"
	digest := strings.Repeat("a", 64)
	for _, v := range []string{digest, "v1.0.0", first} {
		s.Values["block"] = v
		p, e = policy(s, update.Trust{Policy: p}, enc(root))
		if e != nil {
			t.Fatal(e)
		}
	}
	s.ID = "authorize"
	if _, e = policy(s, update.Trust{Policy: p}, enc(root)); e == nil {
		t.Fatal("revived revoked key")
	}
	second := issue()
	p, e = policy(s, update.Trust{Policy: p}, enc(root))
	if e != nil || p.Publisher != second || p.Epoch != 6 || !p.Blocks(update.Entry{Publisher: first}) || !p.Blocks(update.Entry{SHA256: digest}) || !p.Blocks(update.Entry{Version: "1.0.0"}) || p.Blocks(update.Entry{Publisher: second, Version: "1.0.1"}) {
		t.Fatal("lost revocations")
	}
}
func TestRootRequiresConsent(t *testing.T) {
	a := App()
	for _, act := range a.Actions {
		if act.High {
			if !act.Offline {
				t.Fatal("unprotected action", act.ID)
			}
			if _, e := a.Run(act.ID, nil, "zh", nil); e != operator.Cancel {
				t.Fatal(act.ID, e)
			}
		}
	}
}
