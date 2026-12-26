// Package custody handles encrypted operator keys. Raw seeds never enter the
// command line, a configuration file or the audit trail.
package custody

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const Format = "StarAfter/vault/1"

var Invalid = errors.New("Invalid vault, role or credentials / 密钥文件、用途或解锁凭据不匹配")
var Weak = errors.New("Use at least 14 characters / 主密码至少 14 个字符")

type Slot struct {
	Salt []byte `json:"salt"`
	Data []byte `json:"sealed"`
}
type Header struct {
	Format     string `json:"format"`
	Role       string `json:"role"`
	Public     string `json:"public"`
	Generation string `json:"generation"`
	Created    int64  `json:"created"`
}
type Vault struct {
	Header
	Password Slot `json:"password"`
	Rescue   Slot `json:"recovery"`
}

func Random(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
func Public(key ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}
func Recovery() []byte {
	b := Random(20)
	defer clear(b)
	buf := make([]byte, 32)
	base32.StdEncoding.Encode(buf, b)
	return buf
}
func Card(b []byte) string {
	var s []string
	for i := 0; i < len(b); i += 4 {
		s = append(s, string(b[i:min(i+4, len(b))]))
	}
	return strings.Join(s, "-")
}
func Normalize(b []byte) []byte {
	out := bytes.ToUpper(bytes.ReplaceAll(bytes.TrimSpace(b), []byte("-"), nil))
	return out
}
func (h Header) aad(slot string) []byte {
	b, _ := json.Marshal(h)
	return append(b, slot...)
}
func seal(h Header, kind string, cred []byte, s Slot, seed []byte) (Slot, []byte, error) {
	if len(s.Salt) != 16 || len(cred) == 0 || len(cred) > 4096 {
		return Slot{}, nil, Invalid
	}
	key := argon2.IDKey(cred, s.Salt, 3, 64*1024, 4, 32)
	defer clear(key)
	block, e := aes.NewCipher(key)
	if e != nil {
		return Slot{}, nil, e
	}
	a, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return Slot{}, nil, e
	}
	if seed != nil {
		s.Data = a.Seal(nil, nil, seed, h.aad(kind))
		return s, nil, nil
	}
	if len(s.Data) != 32+a.Overhead() {
		return Slot{}, nil, Invalid
	}
	data, e := a.Open(nil, nil, s.Data, h.aad(kind))
	if e != nil {
		return Slot{}, nil, Invalid
	}
	return s, data, nil
}
func Protect(key ed25519.PrivateKey, role string, pass, code []byte) (Vault, error) {
	if len(bytes.Runes(bytes.TrimSpace(pass))) < 14 {
		return Vault{}, Weak
	}
	if len(code) != 32 || len(key) != ed25519.PrivateKeySize || (role != "root" && role != "publisher") {
		return Vault{}, Invalid
	}
	v := Vault{Header: Header{Format, role, Public(key), fmt.Sprintf("%x", Random(12)), time.Now().Unix()}}
	seed := key.Seed()
	defer clear(seed)
	var e error
	v.Password, _, e = seal(v.Header, "password", pass, Slot{Salt: Random(16)}, seed)
	if e != nil {
		return Vault{}, e
	}
	v.Rescue, _, e = seal(v.Header, "recovery", code, Slot{Salt: Random(16)}, seed)
	return v, e
}
func (v Vault) Unlock(role string, cred []byte, recovery bool) (ed25519.PrivateKey, error) {
	if v.Format != Format || v.Role != role {
		return nil, Invalid
	}
	kind, s := "password", v.Password
	if recovery {
		kind, s = "recovery", v.Rescue
		cred = Normalize(cred)
		defer clear(cred)
	}
	_, seed, e := seal(v.Header, kind, cred, s, nil)
	if e != nil {
		return nil, e
	}
	defer clear(seed)
	key := ed25519.NewKeyFromSeed(seed)
	if subtle.ConstantTimeCompare([]byte(Public(key)), []byte(v.Public)) != 1 {
		clear(key)
		return nil, Invalid
	}
	return key, nil
}
func Read(path string) (Vault, error) {
	var v Vault
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 16384 {
		return v, Invalid
	}
	b, e := os.ReadFile(path)
	if e != nil || json.Unmarshal(b, &v) != nil || v.Format != Format || v.Generation == "" {
		return v, Invalid
	}
	return v, nil
}
func Exclusive(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	n, e := f.Write(b)
	if e == nil && n != len(b) {
		e = io.ErrShortWrite
	}
	if e == nil {
		e = f.Sync()
	}
	return errors.Join(e, f.Close())
}
func (v Vault) Save(path string) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if e = Exclusive(path, b); e != nil {
		return e
	}
	raw, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(raw, b) {
		return Invalid
	}
	return nil
}
func (v Vault) Drill(path string, pass, code []byte) error {
	disk, e := Read(path)
	if e != nil || v.Header != disk.Header {
		return Invalid
	}
	for _, rescue := range []bool{false, true} {
		c := pass
		if rescue {
			c = code
		}
		k, e := disk.Unlock(v.Role, c, rescue)
		if e != nil {
			return e
		}
		msg := Random(32)
		ok := ed25519.Verify(k.Public().(ed25519.PublicKey), msg, ed25519.Sign(k, msg))
		clear(k)
		if !ok {
			return Invalid
		}
	}
	return nil
}
