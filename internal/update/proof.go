package update

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/digitorus/pkcs7"
	"github.com/digitorus/timestamp"
)

// An offline review covers the precise signed statement or an individually
// audited legacy asset. A review date is never substituted for a TSA date.
type Entry struct {
	Version   string `json:"version"`
	Target    string `json:"target"`
	SHA256    string `json:"sha256"`
	Publisher string `json:"publisher,omitempty"`
}
type Review struct {
	At      int64   `json:"at"`
	Entries []Entry `json:"entries"`
}

// Request includes the full public statement for the offline reviewer. Only
// the reviewed entries go into the signed catalog, never the untrusted envelope.
type Request struct {
	Review
	Statements []Signed `json:"statements,omitempty"`
}

func (r Request) Check(root string, floor Trust) error {
	if !floor.Authentic(root) || r.Validate() != nil || len(r.Entries) > 32 || r.At != 0 {
		return Invalid
	}
	count := 0
	for _, entry := range r.Entries {
		if floor.Policy.Blocks(entry) {
			return Invalid
		}
		if entry.Publisher == "" {
			continue
		}
		if count >= len(r.Statements) {
			return Invalid
		}
		s := r.Statements[count]
		count++
		if s.Entry() != entry || s.Manifest.Epoch != s.Trust.Policy.Epoch || s.Trust.Policy.Epoch > floor.Policy.Epoch || s.Trust.Policy.Epoch == floor.Policy.Epoch && floor.Signature != s.Trust.Signature ||
			!s.Trust.Authentic(root) || s.Trust.Policy.Blocks(entry) || entry.Publisher == strings.TrimSpace(root) || !verify(entry.Publisher, "release", s.Manifest, s.Signature) ||
			len(s.Manifest.SHA256) == 0 || s.Trust.Policy.From <= 0 || s.Trust.Policy.From > time.Now().Unix() || s.Trust.Policy.From >= s.Trust.Policy.Until {
			return Invalid
		}
		for name, h := range s.Manifest.SHA256 {
			if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || filepath.ToSlash(filepath.Clean(name)) != name || slices.Contains(floor.Policy.Denied, h) || slices.Contains(s.Trust.Policy.Denied, h) {
				return Invalid
			}
			data, e := hex.DecodeString(h)
			if e != nil || len(data) != 32 || hex.EncodeToString(data) != h {
				return Invalid
			}
		}
		if s.Stamp != nil || s.History != nil {
			if s.VerifyWithRoot(root, floor, entry.Version, entry.Target) != nil {
				return Invalid
			}
		}
	}
	if count != len(r.Statements) {
		return Invalid
	}
	return nil
}

type Catalog struct {
	Review    Review `json:"review"`
	Signature string `json:"signature"`
}

func (r Review) Validate() error {
	if len(r.Entries) == 0 || len(r.Entries) > 2048 {
		return Invalid
	}
	seen := map[Entry]bool{}
	for _, e := range r.Entries {
		h, err := hex.DecodeString(e.SHA256)
		if !Stable(e.Version) || len(e.Target) == 0 || len(e.Target) > 256 || filepath.Base(e.Target) != e.Target || strings.ContainsAny(e.Target, "\\/:") || err != nil || len(h) != 32 || hex.EncodeToString(h) != e.SHA256 || seen[e] || e.Publisher != "" && len(decode(e.Publisher)) != 32 {
			return Invalid
		}
		seen[e] = true
	}
	return nil
}
func Endorse(root ed25519.PrivateKey, r Review) (Catalog, error) {
	if err := r.Validate(); err != nil {
		return Catalog{}, err
	}
	r.At = time.Now().Unix()
	return Catalog{r, encode(ed25519.Sign(root, payload("history", r)))}, nil
}
func (c Catalog) Covers(root string, e Entry, floor Trust) bool {
	return floor.Authentic(root) && c.Review.At > 0 && c.Review.At <= time.Now().Unix()+60 && c.Review.Validate() == nil && verify(root, "history", c.Review, c.Signature) && slices.Contains(c.Review.Entries, e) && !floor.Policy.Blocks(e)
}
func (p Policy) Blocks(e Entry) bool {
	return slices.Contains(p.Denied, e.SHA256) || slices.Contains(p.Denied, "v"+e.Version) || e.Publisher != "" && slices.Contains(p.Revoked, e.Publisher)
}
func (s Signed) statement() []byte {
	return payload("timestamp", []string{s.Trust.Signature, s.Signature})
}
func (s Signed) Entry() Entry {
	return Entry{s.Manifest.Version, s.Manifest.System, Hash(s.statement()), s.Trust.Policy.Publisher}
}
func (s Signed) VerifyWithRoot(root string, floor Trust, v, system string) error {
	p, m := s.Trust.Policy, s.Manifest
	if !s.Trust.Authentic(root) || !floor.Authentic(root) || p.Epoch == floor.Policy.Epoch && s.Trust.Signature != floor.Signature || !Stable(v) || v != m.Version || m.System != system || m.Epoch != p.Epoch || p.Publisher == strings.TrimSpace(root) || !verify(p.Publisher, "release", m, s.Signature) || len(m.SHA256) == 0 {
		return Invalid
	}
	for _, t := range []Trust{s.Trust, floor} {
		if t.Policy.Blocks(s.Entry()) {
			return Invalid
		}
		for _, h := range m.SHA256 {
			if slices.Contains(t.Policy.Denied, h) {
				return Invalid
			}
		}
	}
	if p.From <= 0 || p.Until <= p.From || p.From > time.Now().Unix() || s.Stamp == nil && s.History == nil {
		return Invalid
	}
	if system == "archive" {
		if len(m.SHA256) != 1 || s.History == nil || s.Stamp != nil || !s.Trust.Valid(root) {
			return Invalid
		}
		for name, d := range m.SHA256 {
			if !s.History.Covers(root, Entry{Version: v, Target: name, SHA256: d}, floor) {
				return Invalid
			}
		}
		return nil
	}
	if s.History != nil && (!s.History.Covers(root, s.Entry(), floor) || s.History.Review.At < p.From) {
		return Invalid
	}
	if s.Stamp != nil {
		ts, err := s.checkStamp()
		if err != nil || ts.Time.Unix() < p.From || ts.Time.Unix() >= p.Until || ts.Time.After(time.Now().Add(time.Minute)) {
			return Invalid
		}
	}
	return nil
}
func (s Signed) checkStamp() (*timestamp.Timestamp, error) {
	if len(s.Stamp) > 256<<10 || len(s.Trust.Policy.TSA) == 0 {
		return nil, Invalid
	}
	ts, e := timestamp.ParseResponse(s.Stamp)
	h := sha256.Sum256(s.statement())
	if e != nil || ts == nil || ts.HashAlgorithm != crypto.SHA256 || !bytes.Equal(h[:], ts.HashedMessage) || ts.Time.IsZero() {
		return nil, Invalid
	}
	p7, e := pkcs7.Parse(ts.RawToken)
	if e != nil {
		return nil, Invalid
	}
	leaf := p7.GetOnlySigner()
	if leaf == nil || len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageTimeStamping {
		return nil, Invalid
	}
	roots, inter := x509.NewCertPool(), x509.NewCertPool()
	for _, b := range s.Trust.Policy.TSA {
		c, e := x509.ParseCertificate(decode(b))
		if e != nil || !c.IsCA {
			return nil, Invalid
		}
		roots.AddCert(c)
	}
	for _, c := range p7.Certificates {
		if !leaf.Equal(c) {
			inter.AddCert(c)
		}
	}
	if e := p7.VerifyWithOpts(x509.VerifyOptions{CurrentTime: ts.Time, Roots: roots, Intermediates: inter, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping}}); e != nil {
		return nil, Invalid
	}
	return ts, nil
}

func (s *Signed) Timestamp(ctx context.Context, endpoint string) error {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || len(s.Trust.Policy.TSA) == 0 {
		return Invalid
	}
	nonce, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return e
	}
	data, e := timestamp.CreateRequest(bytes.NewReader(s.statement()), &timestamp.RequestOptions{Hash: crypto.SHA256, Certificates: true, Nonce: nonce})
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/timestamp-query")
	client := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Invalid
	}
	b, e := bounded(res.Body, 256<<10)
	if e != nil {
		return e
	}
	s.Stamp = b
	ts, e := s.checkStamp()
	if e != nil || ts.Nonce == nil || nonce.Cmp(ts.Nonce) != 0 {
		return Invalid
	}
	return nil
}

// Provide the offline signer with a public request on absence of evidence.
// Never ignore an invalid token or a conflicting catalog.
func (s *Signed) Prove(ctx context.Context, endpoint, catalog, request string) error {
	if catalog != "" {
		info, e := os.Stat(catalog)
		if e != nil {
			return e
		}
		if info.IsDir() {
			catalog = filepath.Join(catalog, s.Entry().SHA256+".json")
			if _, err := os.Stat(catalog); os.IsNotExist(err) {
				catalog = ""
			} else if err != nil {
				return err
			}
		}
	}
	if catalog != "" {
		b, e := os.ReadFile(catalog)
		if e != nil {
			return e
		}
		var c Catalog
		if json.Unmarshal(b, &c) != nil {
			return Invalid
		}
		s.History = &c
	}
	if endpoint != "" {
		if e := s.Timestamp(ctx, endpoint); e != nil && s.Stamp != nil {
			return Invalid
		}
	}
	if s.Stamp == nil && s.History == nil {
		b, _ := json.MarshalIndent(Request{Review: Review{Entries: []Entry{s.Entry()}}, Statements: []Signed{*s}}, "", "  ")
		if err := os.WriteFile(request, b, 0600); err != nil {
			return err
		}
		return Invalid
	}
	return s.Verify(s.Trust, s.Manifest.Version, s.Manifest.System)
}

func ProductBundle(product, version, platform string) string {
	if product == "starafter" {
		return Bundle(version, platform)
	}
	return "StarAfter-" + product + "-v" + version + "-" + platform + ".zip"
}
func Target(product, platform string) string {
	if product == "starafter" {
		return platform
	}
	return product + "-" + platform
}
func Program(product, system, arch string) string {
	if product == "starafter" {
		return Asset(system, arch)
	}
	return strings.Replace(Asset(system, arch), "starafter-", "starafter-"+product+"-", 1)
}
func Embedded() (Trust, error) { return readPolicy(initial, Trust{}) }
