package update

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/digitorus/timestamp"
)

func testTSA(t *testing.T) (*ecdsa.PrivateKey, *x509.Certificate, string) {
	t.Helper()
	now := time.Now()
	issue := func(c, parent *x509.Certificate, key, issuer *ecdsa.PrivateKey) *x509.Certificate {
		b, e := x509.CreateCertificate(rand.Reader, c, parent, &key.PublicKey, issuer)
		if e != nil {
			t.Fatal(e)
		}
		cert, e := x509.ParseCertificate(b)
		if e != nil {
			t.Fatal(e)
		}
		return cert
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Local test CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(24 * time.Hour)}
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := issue(c, c, k, k)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Local timestamp test"}, NotBefore: c.NotBefore, NotAfter: c.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping}}
	lk, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return lk, issue(leaf, ca, lk, k), encode(ca.Raw)
}
func TestTimestampTransport(t *testing.T) {
	root, key, trust := fixture(t)
	tsa, signer, ca := testTSA(t)
	trust.Policy.TSA = []string{ca}
	trust = Authorize(root, trust.Policy)
	original, err := Sign(key, trust, Manifest{"2.3.4", "darwin", 1, map[string]string{"member": Hash([]byte("trusted"))}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/offline" {
			w.WriteHeader(503)
			return
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/ok", 307)
			return
		}
		raw, e := io.ReadAll(r.Body)
		req, e2 := timestamp.ParseRequest(raw)
		if e != nil || e2 != nil || req.Nonce == nil || r.Header.Get("Content-Type") != "application/timestamp-query" {
			w.WriteHeader(400)
			return
		}
		token := timestamp.Timestamp{HashAlgorithm: crypto.SHA256, HashedMessage: req.HashedMessage, Nonce: req.Nonce, Time: time.Now().UTC(), Policy: asn1.ObjectIdentifier{1, 2, 3, 4}, AddTSACertificate: true}
		if r.URL.Path == "/wrong" {
			token.Nonce = new(big.Int).Add(req.Nonce, big.NewInt(1))
		}
		data, e := token.CreateResponseWithOpts(signer, tsa, crypto.SHA256)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/timestamp-reply")
		_, _ = w.Write(data)
	}))
	defer server.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = prev }()
	c, e := Endorse(root, Review{Entries: []Entry{original.Entry()}})
	if e != nil {
		t.Fatal(e)
	}
	catalog := filepath.Join(t.TempDir(), "catalog.json")
	data, _ := json.Marshal(c)
	if e = os.WriteFile(catalog, data, 0600); e != nil {
		t.Fatal(e)
	}
	s := original
	if s.Prove(t.Context(), server.URL+"/ok", catalog, "") != nil || len(s.Stamp) == 0 || s.History == nil {
		t.Fatal("valid response")
	}
	s = original
	if s.Prove(t.Context(), server.URL+"/wrong", catalog, "") == nil {
		t.Fatal("wrong nonce accepted")
	}
	s = original
	if s.Prove(t.Context(), server.URL+"/offline", catalog, "") != nil || s.Stamp != nil || s.History == nil {
		t.Fatal("unavailable service")
	}
	s = original
	if s.Timestamp(t.Context(), server.URL+"/redirect") == nil {
		t.Fatal("redirect accepted")
	}
}

func TestDualProofAndRevocation(t *testing.T) {
	r, k, tr := fixture(t)
	tsa, signer, ca := testTSA(t)
	tr.Policy.TSA = []string{ca}
	tr = Authorize(r, tr.Policy)
	m := Manifest{"1.2.3", "linux", 1, map[string]string{"x": Hash([]byte("sample"))}}
	secret := encode(k.Seed())
	probe, err := Probe(secret, m.SHA256["x"], tr)
	if err != nil || !CheckProbe(tr.Policy.Publisher, m.SHA256["x"], probe) || CheckProbe(tr.Policy.Publisher, Hash(nil), probe) {
		t.Fatal(err)
	}
	s, e := Sign(k, tr, m)
	if e != nil {
		t.Fatal(e)
	}
	check := func(test string, sig Signed, trust Trust, expected bool) {
		if (sig.Verify(trust, m.Version, m.System) == nil) != expected {
			t.Fatal(test)
		}
	}
	check("no proof", s, tr, false)
	hash := sha256.Sum256(s.statement())
	token := timestamp.Timestamp{HashAlgorithm: crypto.SHA256, HashedMessage: hash[:], Time: time.Now().UTC(), Policy: asn1.ObjectIdentifier{1, 2, 3, 4}, AddTSACertificate: true}
	s.Stamp, e = token.CreateResponseWithOpts(signer, tsa, crypto.SHA256)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.checkStamp(); e != nil {
		t.Fatal("timestamp", e)
	}
	check("timestamp", s, tr, true)
	c, _ := Endorse(r, Review{Entries: []Entry{s.Entry()}})
	s.History = &c
	check("both", s, tr, true)
	bad := s
	bad.Stamp = []byte("not signed")
	check("bad timestamp cannot fall back", bad, tr, false)
	wrong, _ := Endorse(r, Review{Entries: []Entry{{Version: m.Version, Target: "linux", SHA256: Hash(nil)}}})
	bad = s
	bad.History = &wrong
	check("conflicting catalog", bad, tr, false)
	p := tr.Policy
	p.Epoch++
	p.Denied = []string{m.SHA256["x"]}
	check("denied digest", s, Authorize(r, p), false)
	p.Denied = []string{"v1.2.3"}
	check("denied version", s, Authorize(r, p), false)
	p.Denied = nil
	p.Revoked = []string{tr.Policy.Publisher}
	check("compromise", s, Authorize(r, p), false)
	p.Revoked = nil
	p.Until = time.Now().Unix() - 1
	expired := Authorize(r, p)
	m.Epoch = p.Epoch
	if _, e = Sign(k, expired, m); e == nil {
		t.Fatal("expired signer")
	}
	s.Trust = expired
	s.Manifest = m
	s.Signature = encode(ed25519.Sign(k, payload("release", m)))
	s.Stamp = nil
	s.History = nil
	check("expired, no evidence", s, expired, false)
	past, _ := Endorse(r, Review{Entries: []Entry{s.Entry()}})
	s.History = &past
	check("reviewed history", s, expired, true)
}
