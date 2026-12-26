package update

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"path/filepath"
	"strings"
)

// VerifyArchive checks both independent signatures and every member. Files
// are never extracted or executed by the verifier.
func VerifyArchive(root string, floor Trust, v, product, system string, archive, sidecar []byte) error {
	return VerifyArchiveWithCatalog(root, floor, v, product, system, archive, sidecar, nil)
}
func VerifyArchiveWithCatalog(root string, floor Trust, v, product, system string, archive, sidecar []byte, catalog *Catalog) error {
	if !Stable(v) || len(archive) > limit || len(sidecar) > 1<<20 {
		return Invalid
	}
	var outer, inner Signed
	target := Target(product, system)
	name := ProductBundle(product, v, system)
	if json.Unmarshal(sidecar, &outer) != nil || outer.VerifyWithRoot(root, floor, v, target) != nil || outer.Manifest.SHA256[name] != Hash(archive) {
		return Invalid
	}
	z, e := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if e != nil || len(z.File) > 2048 {
		return Invalid
	}
	got := map[string]string{}
	remain := int64(limit)
	seen := false
	for _, f := range z.File {
		n, ok := strings.CutPrefix(f.Name, "StarAfter/")
		if !ok || !f.Mode().IsRegular() || !filepath.IsLocal(n) || strings.ContainsAny(n, `\:`) || filepath.ToSlash(filepath.Clean(n)) != n || f.UncompressedSize64 > uint64(remain) {
			return Invalid
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		data, e := bounded(r, remain)
		r.Close()
		if e != nil {
			return e
		}
		remain -= int64(len(data))
		if n == "dist/signature.json" {
			if seen || len(data) > 1<<20 || json.Unmarshal(data, &inner) != nil {
				return Invalid
			}
			seen = true
			continue
		}
		if strings.HasPrefix(n, "dist/starafter-") {
			n = strings.TrimPrefix(n, "dist/")
		} else if strings.HasPrefix(n, "starafter-") {
			return Invalid
		}
		if got[n] != "" {
			return Invalid
		}
		got[n] = Hash(data)
	}
	if !seen || inner.Trust.Signature != outer.Trust.Signature || inner.VerifyWithRoot(root, floor, v, target) != nil || len(inner.Manifest.SHA256) != len(got) || len(outer.Manifest.SHA256) != len(got)+1 {
		return Invalid
	}
	if catalog != nil && (!catalog.Covers(root, outer.Entry(), floor) || !catalog.Covers(root, inner.Entry(), floor) || catalog.Review.At < outer.Trust.Policy.From) {
		return Invalid
	}
	for n, d := range got {
		if outer.Manifest.SHA256[n] != d || inner.Manifest.SHA256[n] != d {
			return Invalid
		}
	}
	for _, arch := range []string{"amd64", "arm64"} {
		if got[Program(product, system, arch)] == "" {
			return Invalid
		}
	}
	return nil
}
func Probe(seed, challenge string, t Trust) (string, error) {
	key, e := Secret(seed)
	if e != nil {
		return "", e
	}
	defer clear(key)
	if !t.Valid(Root) || encode(key.Public().(ed25519.PublicKey)) != t.Policy.Publisher || len(challenge) != 64 {
		return "", Invalid
	}
	return encode(ed25519.Sign(key, payload("probe", challenge))), nil
}
func CheckProbe(pub, challenge, sig string) bool {
	return len(challenge) == 64 && verify(pub, "probe", challenge, sig)
}
