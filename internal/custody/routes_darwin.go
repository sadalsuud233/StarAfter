package custody

import "strings"

// Numeric output only. Neither reverse lookups nor connectivity probes.
func defaultRoutes(_ map[int]string) ([]string, bool) {
	b, e := run("/usr/sbin/netstat", "-rn")
	if e != nil {
		return nil, true
	}
	var routes []string
	tables := 0
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		if f[0] == "Destination" && f[1] == "Gateway" {
			tables++
			continue
		}
		if !strings.Contains(f[2], "U") || strings.ContainsAny(f[2], "RB") {
			continue
		}
		dst, _, _ := strings.Cut(f[0], "%")
		if dst == "default" || strings.HasSuffix(dst, "/0") || strings.HasSuffix(dst, "/1") {
			kind := "default"
			if strings.HasSuffix(dst, "/1") {
				kind = "/1"
			}
			routes = append(routes, kind)
		}
	}
	return routes, tables == 0
}
