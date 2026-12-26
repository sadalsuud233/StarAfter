package custody

import (
	"encoding/binary"
	"slices"
	"strconv"
	"syscall"
)

func defaultRoutes(names map[int]string) ([]string, bool) {
	b, e := syscall.NetlinkRIB(syscall.RTM_GETROUTE, syscall.AF_UNSPEC)
	if e != nil {
		return nil, true
	}
	messages, e := syscall.ParseNetlinkMessage(b)
	if e != nil || len(messages) == 0 {
		return nil, true
	}
	var routes []string
	for _, m := range messages {
		if m.Header.Type == syscall.NLMSG_ERROR || m.Header.Flags&0x10 != 0 {
			return nil, true
		} // NLM_F_DUMP_INTR
		if m.Header.Type != syscall.RTM_NEWROUTE {
			continue
		}
		if len(m.Data) < syscall.SizeofRtMsg {
			return nil, true
		}
		// rtmsg family, destination prefix length and type.
		if (m.Data[0] != syscall.AF_INET && m.Data[0] != syscall.AF_INET6) || m.Data[1] > 1 || m.Data[7] != syscall.RTN_UNICAST {
			continue
		}
		attrs, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			return nil, true
		}
		n := "/" + strconv.Itoa(int(m.Data[1]))
		for _, a := range attrs {
			if a.Attr.Type == syscall.RTA_OIF && len(a.Value) >= 4 {
				if name := names[int(binary.NativeEndian.Uint32(a.Value))]; name != "" {
					n = name
				}
			}
		}
		if !slices.Contains(routes, n) {
			routes = append(routes, n)
		}
	}
	return routes, false
}
