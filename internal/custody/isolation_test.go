package custody

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
)

func TestOfflineResidual(t *testing.T) {
	for _, c := range []struct {
		name       string
		ips        []string
		active, ok bool
	}{
		{"disconnected", nil, false, true},
		{"Windows APIPA", []string{"169.254.5.10", "fe80::1"}, false, true},
		{"IPv6 link local", []string{"fe80::2"}, false, true},
		{"active link local", []string{"169.254.1.2"}, true, false},
		{"active without IP", nil, true, false},
		{"IPv4 static", []string{"169.254.5.10", "192.168.1.2"}, false, false},
		{"IPv6 ULA", []string{"fe80::1", "fc00::1"}, false, false},
		{"bad input", []string{"not-an-address"}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := link{name: "Ethernet", up: c.active}
			for _, ip := range c.ips {
				l.classify(&net.IPNet{IP: net.ParseIP(ip)})
			}
			s := snapshot{links: []link{l}, proxy: proxyClear}
			r := s.report("zh")
			if r.Ready != c.ok || (r.Err() == nil) != c.ok {
				t.Fatal(r)
			}
			if !c.ok && !errors.Is(r.Err(), Online) {
				t.Fatal("lost offline guard")
			}
			if c.ok && len(c.ips) > 0 && !strings.Contains(r.String(), "无需处理") {
				t.Fatal(r)
			}
		})
	}
}

func TestOfflineBlockers(t *testing.T) {
	for _, c := range []struct {
		name, id string
		s        snapshot
	}{
		{"adapter list", "interfaces", snapshot{interfacesUnknown: true, proxy: proxyClear}},
		{"unknown adapter", "address", snapshot{links: []link{{unknown: true, residual: true}}, proxy: proxyClear}},
		{"tunnel", "tunnel", snapshot{links: []link{{up: true, tunnel: tunnelName("vgate0")}}, proxy: proxyClear}},
		{"route only", "route", snapshot{routes: []string{"VPN"}, proxy: proxyClear}},
		{"route error", "route", snapshot{routesUnknown: true, proxy: proxyClear}},
		{"proxy query error", "proxy", snapshot{}},
		{"system proxy", "proxy", snapshot{proxy: proxyEnabled}},
		{"pac", "proxy", snapshot{proxy: proxyScript}},
		{"WSL", "wsl", snapshot{wsl: true, proxy: proxyClear}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.s.report("en")
			if r.Ready || r.Err() == nil {
				t.Fatal(r)
			}
			for _, row := range r.Checks {
				if row.ID == c.id && (row.Status == "blocked" || row.Status == "unknown") {
					return
				}
			}
			t.Fatal("missing reason", r)
		})
	}
}

func TestIsolationAggregatesAndRedacts(t *testing.T) {
	s := snapshot{links: []link{{name: "wifi", up: true}, {name: "vgate0", up: true, tunnel: true}, {name: "usb", residual: true}}, proxy: proxyEnabled, routes: []string{"wifi"}}
	s.environment([]string{"http_proxy=secret-value", "SOCKS_PROXY=secret-value", "WSL_DISTRO_NAME=secret-value", "FTP_PROXY="})
	r := s.report("zh")
	b, e := json.Marshal(r)
	if e != nil || strings.Contains(string(b)+r.String(), "secret-value") || strings.Contains(string(b), "FTP_PROXY") || r.Ready {
		t.Fatal("report")
	}
	for _, word := range []string{"HTTP_PROXY", "SOCKS_PROXY", "WSL", "wifi", "系统代理", "隧道", "无需处理", "路由"} {
		if !strings.Contains(string(b), word) {
			t.Fatal(word)
		}
	}
	s = snapshot{proxy: proxyClear}
	if !s.report("en").Ready {
		t.Fatal("status cached")
	}
	if safeLabel("bad\r\n\x1bname") != "badname" {
		t.Fatal("control characters")
	}
}
