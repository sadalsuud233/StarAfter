package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"starafter/internal/update"
	"strings"
)

func signPlatform(out, v, platform, product string, names []string, sums, secret, catalog string) error {
	seed, e := update.Secret(secret)
	if e != nil {
		return e
	}

	defer clear(seed)
	b, e := os.ReadFile("internal/update/trust.json")
	if e != nil {
		return e
	}
	var t update.Trust
	if json.Unmarshal(b, &t) != nil {
		return update.Invalid
	}
	raw, e := exec.Command("git", "ls-files", "-z").Output()
	if e != nil {
		return e
	}
	list := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	target := update.Target(product, platform)
	if product != "starafter" {
		list = []string{"VERSION", "LICENSE", "THIRD_PARTY_NOTICES.txt", "docs/maintainer.md", "docs/maintainer.zh-CN.md", "internal/update/root.pub", "internal/update/trust.json"}
	}
	manifest := update.Manifest{Version: v, System: target, Epoch: t.Policy.Epoch, SHA256: map[string]string{}}
	for _, f := range list {
		if strings.HasSuffix(f, ".seed") || strings.HasSuffix(f, ".vault") || strings.HasSuffix(f, ".private") || strings.Contains(f, ".env") {
			return update.Invalid
		}
		data, e := os.ReadFile(f)
		if e != nil {
			return e
		}
		manifest.SHA256[f] = update.Hash(data)
	}
	if manifest.SHA256["VERSION"] == "" || manifest.SHA256["internal/update/root.pub"] == "" {
		return update.Invalid
	}
	for _, n := range names {
		data, e := os.ReadFile(filepath.Join(out, n))
		if e != nil {
			return e
		}
		manifest.SHA256[n] = update.Hash(data)
	}
	manifest.SHA256["dist/SHA256SUMS"] = update.Hash([]byte(sums))
	var audit update.Request
	sign := func() ([]byte, error) {
		s, e := update.Sign(seed, t, manifest)
		if e != nil {
			return nil, e
		}
		request := filepath.Join(out, "review-"+target+"-"+s.Entry().SHA256+".json")
		if e = s.Prove(context.Background(), os.Getenv("STARAFTER_TSA_URL"), catalog, request); e != nil {
			return nil, fmt.Errorf("proof unavailable or invalid, inspect timestamp or public review request %s: %w", request, e)
		}
		audit.Entries = append(audit.Entries, s.Entry())
		audit.Statements = append(audit.Statements, s)
		return json.Marshal(s)
	}
	proof, e := sign()
	if e != nil {
		return e
	}
	name := update.ProductBundle(product, v, platform)
	file := filepath.Join(out, name)
	if e = writeZip(file, out, list, names, sums, proof); e != nil {
		return e
	}
	data, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	manifest.SHA256 = maps.Clone(manifest.SHA256)
	manifest.SHA256[name] = update.Hash(data)
	sums += fmt.Sprintf("%s  %s\n", manifest.SHA256[name], name)
	proof, e = sign()
	if e != nil {
		return e
	}
	if e = os.WriteFile(file+".sig.json", proof, 0644); e != nil {
		return e
	}
	if audit.Check(update.Root, t) != nil {
		return update.Invalid
	}
	public, e := json.MarshalIndent(audit, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(out, "history-"+target+".json"), public, 0600); e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(out, "SHA256SUMS-"+target), []byte(sums), 0644)
}
