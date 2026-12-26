package custody

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"slices"
	"strconv"
	"unsafe"
)

// The absence of FlagUp alone may mean an unknown operational state.
func confirmedDown(index int) bool {
	row := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	if windows.GetIfEntry2Ex(0, &row) != nil {
		return false
	}
	switch row.OperStatus {
	case windows.IfOperStatusDown, windows.IfOperStatusNotPresent, windows.IfOperStatusLowerLayerDown:
		return true
	}
	return false
}

func systemProxy() proxyState {
	k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if e != nil {
		return proxyUnknown
	}
	defer k.Close()
	on, _, e := k.GetIntegerValue("ProxyEnable")
	if e != nil && e != registry.ErrNotExist {
		return proxyUnknown
	}
	if on != 0 {
		return proxyEnabled
	}
	url, _, e := k.GetStringValue("AutoConfigURL")
	if e != nil && e != registry.ErrNotExist {
		return proxyUnknown
	}
	if url != "" {
		return proxyScript
	}
	return proxyClear
}

// GetIpForwardTable2 reads both address families locally, without a probe.
func defaultRoutes(names map[int]string) ([]string, bool) {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_UNSPEC, &table) != nil || table == nil {
		return nil, true
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var routes []string
	for _, r := range table.Rows() {
		if r.DestinationPrefix.PrefixLength > 1 || r.Loopback != 0 {
			continue
		}
		n := names[int(r.InterfaceIndex)]
		if n == "" {
			n = "#" + strconv.Itoa(int(r.InterfaceIndex))
		}
		if !slices.Contains(routes, n) {
			routes = append(routes, n)
		}
	}
	return routes, false
}
