// Package update verifies release authority and platform-specific artifacts.
package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed root.pub
var Root string

//go:embed trust.json
var initial []byte

type Policy struct {
	From      int64    `json:"from,omitempty"`
	Denied    []string `json:"denied,omitempty"`
	TSA       []string `json:"tsa_roots,omitempty"`
	Epoch     uint64   `json:"epoch"`
	Publisher string   `json:"publisher"`
	Until     int64    `json:"until"`
	Revoked   []string `json:"revoked"`
}
type Trust struct {
	Policy    Policy `json:"policy"`
	Signature string `json:"signature"`
}
type Manifest struct {
	Version string            `json:"version"`
	System  string            `json:"system"`
	Epoch   uint64            `json:"epoch"`
	SHA256  map[string]string `json:"sha256"`
}
type Signed struct {
	Stamp     []byte   `json:"timestamp,omitempty"`
	History   *Catalog `json:"history,omitempty"`
	Trust     Trust    `json:"trust"`
	Manifest  Manifest `json:"manifest"`
	Signature string   `json:"signature"`
}

var Invalid = errors.New("untrusted or inconsistent update / 签名、密钥或升级包校验失败")

func encode(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
func decode(s string) []byte {
	b, e := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if e != nil {
		return nil
	}
	return b
}
func Secret(s string) (ed25519.PrivateKey, error) {
	seed := decode(s)
	if len(seed) != ed25519.SeedSize {
		return nil, Invalid
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
func payload(role string, x any) []byte {
	b, _ := json.Marshal(x)
	return append([]byte("StarAfter/"+role+"/v1\n"), b...)
}
func verify(key, role string, x any, sig string) bool {
	pub := decode(key)
	return len(pub) == ed25519.PublicKeySize && ed25519.Verify(pub, payload(role, x), decode(sig))
}
func Authorize(key ed25519.PrivateKey, p Policy) Trust {
	return Trust{p, encode(ed25519.Sign(key, payload("root", p)))}
}
func (t Trust) Authentic(root string) bool {
	return t.Policy.Epoch > 0 && verify(root, "root", t.Policy, t.Signature)
}
func (t Trust) Valid(root string) bool {
	if !t.Authentic(root) || t.Policy.From <= 0 || t.Policy.From > time.Now().Unix() || t.Policy.Until <= time.Now().Unix() || len(decode(t.Policy.Publisher)) != 32 || t.Policy.Publisher != encode(decode(t.Policy.Publisher)) || t.Policy.Publisher == strings.TrimSpace(root) {
		return false
	}
	for _, r := range t.Policy.Revoked {
		if r == t.Policy.Publisher {
			return false
		}
	}
	return true
}
func Hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func Sign(key ed25519.PrivateKey, t Trust, m Manifest) (Signed, error) {
	if !t.Valid(Root) || t.Policy.Publisher != encode(key.Public().(ed25519.PublicKey)) || t.Policy.Epoch != m.Epoch || !Stable(m.Version) {
		return Signed{}, Invalid
	}
	return Signed{Trust: t, Manifest: m, Signature: encode(ed25519.Sign(key, payload("release", m)))}, nil
}
func (s Signed) Verify(floor Trust, v, system string) error {
	return s.VerifyWithRoot(Root, floor, v, system)
}

var stable = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func Stable(v string) bool { return stable.MatchString(v) }
func Newer(v, old string) bool {
	if !Stable(v) || !Stable(old) {
		return false
	}
	for i, x := range strings.Split(v, ".") {
		a, _ := strconv.Atoi(x)
		b, _ := strconv.Atoi(strings.Split(old, ".")[i])
		if a != b {
			return a > b
		}
	}
	return false
}
func Bundle(v, system string) string { return "StarAfter-v" + v + "-" + system + ".zip" }
func Asset(system, arch string) string {
	s := "starafter-" + system + "-" + arch
	if system == "windows" {
		s += ".exe"
	}
	return s
}
