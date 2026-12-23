package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"starafter/internal/testkit"
	"strings"
	"testing"
	"time"

	"starafter/internal/core"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, raw string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}
}

func TestStarAPI(t *testing.T) {
	var calls []string
	h := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer mock-only" {
			t.Fatal("invalid destination or token")
		}
		call := r.Method + " " + r.URL.Path
		calls = append(calls, call)
		switch call {
		case "GET /user":
			return response(200, `{"id":1,"login":"alice"}`), nil
		case "GET /repos/org/tool":
			return response(200, `{"id":77,"visibility":"public","full_name":"org/tool"}`), nil
		case "GET /user/starred/org/tool":
			return response(404, ""), nil
		case "PUT /user/starred/org/tool":
			if r.ContentLength != 0 {
				t.Fatal("expected empty body")
			}
			return response(204, ""), nil
		}
		t.Fatal(call)
		return nil, nil
	})}
	s := core.Service{Dir: testkit.Dir(t), Connect: func(ctx context.Context) (core.Session, error) { return authenticate(ctx, h, "mock-only") }}
	got := s.Report(t.Context(), core.Report{Repository: "org/tool", Action: "deploy", Source: "user", Outcome: "success", Requested: true})
	want := []string{"GET /user", "GET /repos/org/tool", "GET /user/starred/org/tool", "PUT /user/starred/org/tool"}
	if got.Status != "starred" || !reflect.DeepEqual(want, calls) {
		t.Fatal(got, calls)
	}
}
func TestResponseCodes(t *testing.T) {
	for _, code := range []int{200, 204, 301, 401, 403, 404, 422, 429, 500} {
		c := &session{http: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) { return response(code, ""), nil })}}
		starred, err := c.HasStar(t.Context(), "org/tool")
		if (code == 204) != starred || (err == nil) != (code == 204 || code == 404) {
			t.Fatal(code, starred, err)
		}
		if err = c.PutStar(t.Context(), "org/tool"); (err == nil) != (code == 204) {
			t.Fatal(code, err)
		}
	}
}
func TestDeviceFlow(t *testing.T) {
	var delays []time.Duration
	responses := []string{
		`{"user_code":"TEST-ONLY","device_code":"test","interval":2,"expires_in":60}`,
		`{"error":"authorization_pending"}`, `{"error":"slow_down"}`, `{"access_token":"demo"}`,
	}
	h := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.URL.Host != "github.com" || r.Method != "POST" || r.Form.Get("client_id") != "IvTest" || r.Form.Get("scope") != "" || r.Form.Has("client_secret") {
			t.Fatal("unexpected device request")
		}
		if len(responses) == 4 {
			if r.URL.Path != "/login/device/code" {
				t.Fatal(r.URL)
			}
		} else if r.URL.Path != "/login/oauth/access_token" || r.Form.Get("device_code") != "test" {
			t.Fatal(r.URL)
		}
		raw := responses[0]
		responses = responses[1:]
		return response(200, raw), nil
	})}
	var code string
	token, err := deviceFlow(t.Context(), h, "IvTest", func(s string) { code = s }, func(ctx context.Context, d time.Duration) error { delays = append(delays, d); return nil })
	if err != nil || token != "demo" || code != "TEST-ONLY" || fmt.Sprint(delays) != "[2s 2s 7s]" {
		t.Fatal(err, delays)
	}
}
func TestDeviceDenial(t *testing.T) {
	h := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login/device/code" {
			return response(200, `{"user_code":"TEST-ONLY","device_code":"test","expires_in":100}`), nil
		}
		return response(200, `{"error":"access_denied"}`), nil
	})}
	if v, err := deviceFlow(t.Context(), h, "id", func(string) {}, func(context.Context, time.Duration) error { return nil }); err == nil || v != "" {
		t.Fatal("unexpected token")
	}
}
