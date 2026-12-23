package github

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"starafter/internal/core"
	"starafter/internal/testkit"
)

func TestCredentialFallback(t *testing.T) {
	// Exercise the whole login and logout path without starting gh, a browser,
	// making a network request, or touching the OS credential store.
	t.Setenv("PATH", testkit.Dir(t))
	t.Setenv("STARAFTER_CLIENT_ID", "")
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	prior := client
	t.Cleanup(func() { client = prior })
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/login/device/code":
			return response(200, `{"user_code":"MOCK-ONLY","device_code":"mock","expires_in":10,"interval":1}`), nil
		case "/login/oauth/access_token":
			return response(200, `{"access_token":"simulated"}`), nil
		case "/user":
			if r.Header.Get("Authorization") != "Bearer simulated" {
				t.Fatal("unexpected credential")
			}
			return response(200, `{"id":8,"login":"mock-user"}`), nil
		}
		t.Fatalf("unexpected path %s", r.URL.Path)
		return nil, nil
	})}
	if _, err := Connect(t.Context()); !errors.Is(err, core.ErrLogin) {
		t.Fatal(err)
	}
	if err := Login(t.Context(), "en", "IvExample", true); err != nil {
		t.Fatal(err)
	}
	s, err := Connect(t.Context())
	if err != nil || s.Account().ID != 8 {
		t.Fatal(err)
	}
	if err := Logout(); err != nil {
		t.Fatal(err)
	}
	if _, err := Connect(t.Context()); !errors.Is(err, core.ErrLogin) {
		t.Fatal("credential remained")
	}
}
func TestGhSessionEnvironment(t *testing.T) {
	t.Setenv("GH_TOKEN", "test-only")
	t.Setenv("GITHUB_TOKEN", "test-only")
	t.Setenv("GH_DEBUG", "api")
	t.Setenv("GH_HOST", "internal.example")
	for _, v := range gh(t.Context(), "auth", "token").Env {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "GH_TOKEN", "GITHUB_TOKEN", "GH_DEBUG", "GH_HOST":
			t.Errorf("leaked %s", k)
		}
	}
}
