//go:build !windows

package agents

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"github.com/zalando/go-keyring"
)

func seal(raw, aad []byte, open bool) ([]byte, error) {
	const svc = "StarAfter Backups"
	s, e := keyring.Get(svc, "vault-v1")
	if errors.Is(e, keyring.ErrNotFound) && !open {
		buf := make([]byte, 32)
		if _, e = rand.Read(buf); e != nil {
			return nil, e
		}
		s = base64.StdEncoding.EncodeToString(buf)
		if e = keyring.Set(svc, "vault-v1", s); e != nil {
			return nil, e
		}
		s, e = keyring.Get(svc, "vault-v1")
	}
	if e != nil {
		return nil, e
	}
	key, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		return nil, e
	}
	return cryptBackup(key, raw, aad, open)
}
