package custody

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"starafter/internal/update"
	"strings"
	"time"
)

var Online = errors.New("Offline check failed. Disconnect network, VPN and proxy before unlocking / 无法确认离线，请断开网络、VPN 和代理")
var Storage = errors.New("Choose a local physical drive outside synchronized folders and repositories / 请选择云同步目录、代码仓库以外的本机物理磁盘")

func run(prog string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.WaitDelay = time.Second
	return cmd.Output()
}
func (d Device) ID() string { return update.Hash([]byte(d.Disk)) }

type Device struct {
	Disk      string
	Removable bool
}

func Safe(path string) error {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") {
		return Storage
	}
	abs := filepath.Clean(path)
	if runtime.GOOS == "windows" && !plainVolumePath(abs) {
		return Storage
	}
	lc := strings.ToLower(filepath.ToSlash(abs))
	for _, v := range []string{"onedrive", "dropbox", "google drive", "googledrive", "icloud", "mobile documents", "cloudstorage", "nextcloud", "owncloud", "syncthing", "baidunetdisk", "坚果云", "阿里云盘", "百度网盘", "坚果雲", "nutstore", "megasync", "box sync", "seafile", "/smb/", "/gvfs/", "/dav/"} {
		if strings.Contains(lc, v) {
			return Storage
		}
	}
	for _, k := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial", "DROPBOX", "STARAFTER_SYNC_ROOT"} {
		for _, root := range filepath.SplitList(os.Getenv(k)) {
			if root != "" && strings.HasPrefix(lc+"/", strings.ToLower(filepath.ToSlash(filepath.Clean(root)))+"/") {
				return Storage
			}
		}
	}
	for p := abs; ; p = filepath.Dir(p) {
		st, e := os.Lstat(p)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return Storage
		}
		for _, m := range []string{".git", ".dropbox", ".stfolder", ".sync", ".owncloudsync.log", ".nextcloudsync.log"} {
			if _, err := os.Lstat(filepath.Join(p, m)); !os.IsNotExist(err) {
				return Storage
			}
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	return nil
}
func Inspect(dir string) (Device, error) {
	if Safe(dir) != nil {
		return Device{}, Storage
	}
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(dir)
		if len(volume) != 2 || volume[1] != ':' || volume[0] < 'A' || volume[0] > 'z' {
			return Device{}, Storage
		}
		script := `$ErrorActionPreference='Stop';$p=Get-Partition -DriveLetter ` + string(volume[0]) + `; $d=$p|Get-Disk; if(@($d).Count -ne 1 -or $d.BusType -in 'Virtual','File Backed Virtual','iSCSI','Spaces','Unknown' -or !$d.UniqueId){exit 1}; @{Disk=[string]$d.UniqueId;Removable=($d.BusType -in 'USB','SD','MMC')}|ConvertTo-Json -Compress`
		var d Device
		b, e := run(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NonInteractive", "-NoProfile", "-Command", script)
		if e == nil && json.Unmarshal(b, &d) == nil && strings.TrimSpace(d.Disk) != "" {
			return d, nil
		}
	} else if runtime.GOOS == "linux" {
		b, e := run("/usr/bin/findmnt", "-n", "-o", "SOURCE", "--target", dir)
		if e != nil {
			return Device{}, Storage
		}
		source, _, _ := strings.Cut(strings.TrimSpace(string(b)), "[")
		if !strings.HasPrefix(source, "/dev/") {
			return Device{}, Storage
		}
		b, e = run("/usr/bin/lsblk", "-isnro", "TYPE,RM,TRAN,WWN,SERIAL", source)
		if e != nil {
			return Device{}, Storage
		}
		var found Device
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 4 && fields[0] == "disk" {
				if found.Disk != "" {
					return Device{}, Storage
				}
				found = Device{strings.Join(fields[3:], " "), fields[1] == "1" || fields[2] == "usb"}
			}
		}
		if found.Disk != "" {
			return found, nil
		}
	} else if runtime.GOOS == "darwin" {
		// diskutil accepts the volume mount point. Resolve nested folders with df.
		df, err := run("/bin/df", "-P", dir)
		if err != nil {
			return Device{}, Storage
		}
		lines := strings.Split(strings.TrimSpace(string(df)), "\n")
		if len(lines) != 2 {
			return Device{}, Storage
		}
		dev := strings.Fields(lines[1])
		if len(dev) < 1 || !strings.HasPrefix(dev[0], "/dev/disk") {
			return Device{}, Storage
		}
		b, e := run("/usr/sbin/diskutil", "info", dev[0])
		if e != nil {
			return Device{}, Storage
		}
		fields := map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			k, v, _ := strings.Cut(line, ":")
			fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		disk := fields["Part of Whole"]
		if s := strings.TrimRight(fields["APFS Physical Store"], "0123456789"); strings.HasSuffix(s, "s") {
			disk = strings.TrimSuffix(s, "s")
		}
		if disk == "" || !strings.HasPrefix(disk, "disk") {
			return Device{}, Storage
		}
		b, e = run("/usr/sbin/diskutil", "info", disk)
		if e != nil {
			return Device{}, Storage
		}
		hw, err := run("/usr/sbin/ioreg", "-p", "IOUSB", "-l", "-w", "0")
		if err != nil {
			return Device{}, Storage
		}
		// A BSD disk number can be reused after removal. Require a unique serial.
		if strings.Contains(string(b), "USB") {
			var serial string
			for _, line := range strings.Split(string(hw), "\n") {
				if strings.Contains(line, `"USB Serial Number" = `) {
					if serial != "" {
						return Device{}, Storage
					}
					_, v, _ := strings.Cut(line, " = ")
					serial = strings.Trim(v, " \"")
				}
			}
			if serial != "" {
				return Device{serial, true}, nil
			}
		}
		if fields["Device Location"] == "Internal" {
			return Device{"internal", false}, nil
		}
	}
	return Device{}, Storage
}
