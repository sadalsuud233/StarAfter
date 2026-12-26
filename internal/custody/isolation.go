package custody

import (
	"fmt"
	"net"
	"os"
	"strings"
	"unicode"

	"starafter/internal/local"
)

type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}
type IsolationReport struct {
	Ready   bool    `json:"ready"`
	Summary string  `json:"summary"`
	Checks  []Check `json:"checks"`
}

func (r *IsolationReport) String() string {
	var b strings.Builder
	b.WriteString(r.Summary)
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "\n[%s] %s — %s", c.Status, c.Label, c.Detail)
	}
	return b.String()
}
func (r *IsolationReport) Error() string { return r.String() }
func (r *IsolationReport) Unwrap() error { return Online }
func (r *IsolationReport) Err() error {
	if !r.Ready {
		return r
	}
	return nil
}

type link struct {
	name                                 string
	up, tunnel, residual, other, unknown bool
}
type snapshot struct {
	links             []link
	interfacesUnknown bool
	routes            []string
	routesUnknown     bool
	proxy             proxyState
	env               []string
	wsl               bool
}
type proxyState int

const (
	proxyUnknown proxyState = iota
	proxyClear
	proxyEnabled
	proxyScript
	proxyNotApplicable
)

// Only the adapter label is shown. Never include IPs, gateway addresses,
// proxy values, system command output or registry errors in the report.
func safeLabel(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	if len([]rune(s)) > 64 {
		s = string([]rune(s)[:64]) + "…"
	}
	return s
}
func (l *link) classify(address net.Addr) {
	ip, ok := address.(*net.IPNet)
	if !ok || ip == nil || ip.IP.To16() == nil {
		l.unknown = true
		return
	}
	if ip.IP.IsLinkLocalUnicast() {
		l.residual = true
	} else {
		l.other = true
	}
}
func tunnelName(name string) bool {
	name = strings.ToLower(name)
	for _, p := range []string{"tun", "utun", "tap", "wg", "vgate", "ppp", "tailscale", "zerotier", "wintun", "wireguard", "vpn"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return strings.Contains(name, " vpn")
}
func (s *snapshot) environment(env []string) {
	for _, v := range env {
		k, v, _ := strings.Cut(v, "=")
		if v == "" {
			continue
		}
		k = strings.ToUpper(k)
		switch k {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "FTP_PROXY", "SOCKS_PROXY":
			s.env = append(s.env, k)
		case "WSL_DISTRO_NAME":
			s.wsl = true
		}
	}
}
func InspectIsolation(lang local.Lang) *IsolationReport {
	var s snapshot
	interfaces, e := net.Interfaces()
	s.interfacesUnknown = e != nil || len(interfaces) == 0
	names := map[int]string{}
	for _, i := range interfaces {
		names[i.Index] = safeLabel(i.Name)
		if i.Flags&net.FlagLoopback != 0 {
			continue
		}
		l := link{name: names[i.Index], up: i.Flags&(net.FlagUp|net.FlagRunning) != 0, tunnel: i.Flags&net.FlagPointToPoint != 0 || tunnelName(i.Name)}
		if !l.up {
			addrs, err := i.Addrs()
			l.unknown = err != nil
			for _, a := range addrs {
				l.classify(a)
			}
		}
		if !l.up && l.residual && !confirmedDown(i.Index) {
			l.unknown = true
		}
		s.links = append(s.links, l)
	}
	s.routes, s.routesUnknown = defaultRoutes(names)
	s.environment(os.Environ())
	s.proxy = systemProxy()
	return s.report(lang)
}
func Offline() error { return InspectIsolation("en").Err() }

func (s snapshot) report(lang local.Lang) *IsolationReport {
	t := lang.Text
	r := &IsolationReport{Ready: true}
	add := func(id, status, label, detail string) {
		r.Checks = append(r.Checks, Check{id, status, label, detail})
		if status == "blocked" || status == "unknown" {
			r.Ready = false
		}
	}
	var down, residual []string
	if s.interfacesUnknown {
		add("interfaces", "unknown", t("Network adapters", "网卡"), t("Unable to list adapters. Check system permissions and retry.", "无法枚举网卡，请检查系统权限后重试。"))
	}
	for _, l := range s.links {
		switch {
		case l.up && l.tunnel:
			add("tunnel", "blocked", l.name, t("Active tunnel. Disconnect the VPN and quit its tunnel service.", "隧道仍在运行。请断开 VPN 并退出相应的隧道服务。"))
		case l.up:
			add("adapter", "blocked", l.name, t("Active interface. Disconnect the link or stop its virtual network.", "网卡仍在运行。请断开连接或停止对应的虚拟网络。"))
		case l.unknown:
			add("address", "unknown", l.name, t("Cannot confirm link state or addresses. Retry after the adapter settles.", "无法核实连接状态或地址，请等网卡状态稳定后重试。"))
		case l.other:
			add("address", "blocked", l.name, t("Down but retains a non-link-local address. Check static settings or disable this adapter.", "已断开但仍有非链路本地地址。请检查静态配置或停用这块网卡。"))
		case l.residual:
			residual = append(residual, l.name)
		default:
			down = append(down, l.name)
		}
	}
	if len(down) > 0 || len(s.links) == 0 && !s.interfacesUnknown {
		add("interfaces", "ok", t("No active link", "未连接的网卡"), strings.Join(down, ", ")+t(" · No external link on these adapters.", " · 未发现活动连接。"))
	}
	if len(residual) > 0 {
		add("residual", "info", t("Local addresses only", "已断开 · 仅剩链路本地地址"), strings.Join(residual, ", ")+t(" · No action needed.", " · 无需处理。"))
	}
	routes := t("IPv4 / IPv6 routes", "IPv4 / IPv6 路由")
	if s.routesUnknown {
		add("route", "unknown", routes, t("Cannot verify routes. Check permissions and retry.", "无法核实路由表，请检查系统权限后重试。"))
	} else if len(s.routes) > 0 {
		add("route", "blocked", routes, strings.Join(s.routes, ", ")+t(" · Default or split route present. Disconnect its network or VPN.", " · 仍有默认或分流路由，请断开对应网络或 VPN。"))
	} else {
		add("route", "ok", routes, t("No default or /1 split routes.", "未发现默认路由或 /1 分流路由。"))
	}
	proxy := t("System proxy", "系统代理")
	switch s.proxy {
	case proxyClear:
		add("proxy", "ok", proxy, t("Off.", "已关闭。"))
	case proxyScript:
		add("proxy", "blocked", proxy, t("Disable the automatic proxy configuration script.", "请关闭网络代理设置中的自动配置脚本。"))
	case proxyEnabled:
		add("proxy", "blocked", proxy, t("Turn off the system proxy in network settings, then quit the proxy app.", "请在系统网络设置中关闭代理，并退出代理程序。"))
	case proxyNotApplicable:
		add("proxy", "info", proxy, t("No supported desktop proxy settings. Check your proxy app manually.", "此桌面没有可读取的代理设置，请自行核实代理软件。"))
	default:
		add("proxy", "unknown", proxy, t("Cannot read proxy settings. Check permissions and retry.", "无法读取代理设置，请检查权限后重试。"))
	}
	env := t("Proxy variables", "代理环境变量")
	if len(s.env) > 0 {
		add("environment", "blocked", env, strings.Join(s.env, ", ")+t(" · Quit the proxy app and reopen the tool without these variables.", " · 请退出代理程序，在未设置这些变量的环境中重新打开工具。"))
	} else {
		add("environment", "ok", env, t("None set.", "未设置。"))
	}
	if s.wsl {
		add("wsl", "blocked", "WSL", t("Use the native tool on an isolated host.", "请在离线主机上运行原生程序。"))
	}
	r.Summary = t("Offline checks passed. Eject key media before reconnecting.", "离线检查通过。请先弹出密钥介质，再恢复网络。")
	if !r.Ready {
		r.Summary = t("Isolation not confirmed. Resolve the marked items before unlocking.", "离线检查未通过。请先处理标记的项目，再解锁密钥。")
	}
	return r
}
