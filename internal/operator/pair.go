package operator

import (
	"fmt"
	"path/filepath"
	"starafter/internal/custody"
	"strings"
)

var protectedDevice = custody.InspectProtected

type devicePair [2]custody.Device

func (s *Session) mixedPair() (devicePair, error) {
	var pair devicePair
	if s.File("drive") == "" || s.File("local-backup") == "" {
		return pair, custody.ErrPair
	}
	var failures []string
	for i, k := range []string{"drive", "local-backup"} {
		path := s.File(k)
		d, err := protectedDevice(path, i == 0)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s %s", filepath.VolumeName(path), err))
			continue
		}
		if d.Removable != (i == 0) || d.Disk == "" {
			return pair, custody.ErrPair
		}
		pair[i] = d
	}
	if len(failures) > 0 {
		return pair, fmt.Errorf("%s", strings.Join(failures, "\n"))
	}
	if strings.EqualFold(strings.TrimSpace(pair[0].Disk), strings.TrimSpace(pair[1].Disk)) {
		return pair, custody.ErrPair
	}
	return pair, nil
}
func (s *Session) CheckPair() (string, error) {
	pair, e := s.mixedPair()
	if e != nil {
		return "", e
	}
	return fmt.Sprintf(s.Text("Two distinct protected volumes verified. USB %s / internal %s. Read-only check.", "两块独立物理盘的加密保护已通过只读核验。移动盘 %s / 内置盘 %s。"), pair[0].ID()[:12], pair[1].ID()[:12]), nil
}
func (s *Session) inspectCopy(dir string, idx int) (custody.Device, error) {
	if s.File("local-backup") != "" {
		return protectedDevice(dir, idx == 0)
	}
	return inspect(dir)
}
