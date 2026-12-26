package custody

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrProtectionUnknown = errors.New("Cannot verify BitLocker. Run the read-only pair check in a trusted administrator terminal / 无法读取 BitLocker 状态，请本人在可信的管理员终端运行双盘检查")
var ErrProtectionOff = errors.New("Use a fully encrypted volume with BitLocker protection active / 请选择已完成加密且 BitLocker 保护开启的卷")
var ErrPair = errors.New("Select a removable primary and a separate encrypted internal disk / 请选择移动主盘和另一块独立加密内置盘")

type volumeProof struct {
	Disk       string
	Bus        string
	ReadOnly   bool
	Protection *int
	Conversion *int
}

func (p volumeProof) validate(removable bool) (Device, error) {
	if strings.TrimSpace(p.Disk) == "" || p.ReadOnly {
		return Device{}, Storage
	}
	switch strings.ToUpper(p.Bus) {
	case "USB", "SD", "MMC":
		if !removable {
			return Device{}, ErrPair
		}
	case "NVME", "SATA", "ATA", "SAS", "SCM", "UFS":
		if removable {
			return Device{}, ErrPair
		}
	default:
		return Device{}, ErrPair
	}
	if p.Protection == nil || p.Conversion == nil {
		return Device{}, ErrProtectionUnknown
	}
	if *p.Protection != 1 || *p.Conversion != 1 {
		return Device{}, ErrProtectionOff
	}
	return Device{Disk: p.Disk, Removable: removable}, nil
}

// InspectProtected obtains the identity and live protection state together.
// No privilege elevation, automatic encryption or mount changes.
func InspectProtected(dir string, removable bool) (Device, error) {
	if runtime.GOOS != "windows" {
		return Device{}, errors.New("USB + internal mode requires Windows BitLocker / 移动盘加内置盘模式需要 Windows BitLocker")
	}
	if Safe(dir) != nil {
		return Device{}, Storage
	}
	vol := strings.ToUpper(filepath.VolumeName(dir))
	if len(vol) != 2 || vol[1] != ':' || vol[0] < 'A' || vol[0] > 'Z' {
		return Device{}, Storage
	}
	script := `$ErrorActionPreference='Stop'
 $letter='` + vol[:1] + `'
 $p=Get-Partition -DriveLetter $letter
 $d=$p|Get-Disk
 if(@($p).Count -ne 1 -or @($d).Count -ne 1 -or !$d.UniqueId -or $d.IsOffline){exit 1}
 $result=@{Disk=[string]$d.UniqueId;Bus=[string]$d.BusType;ReadOnly=[bool]($p.IsReadOnly -or $d.IsReadOnly)}
 try{
  $v=Get-CimInstance -Namespace 'root\cimv2\security\MicrosoftVolumeEncryption' -ClassName Win32_EncryptableVolume -Filter ("DriveLetter='"+$letter+":'")
  if(@($v).Count -eq 1 -and $v.DeviceID -in $p.AccessPaths){
   $protection=Invoke-CimMethod -InputObject $v -MethodName GetProtectionStatus
   $conversion=Invoke-CimMethod -InputObject $v -MethodName GetConversionStatus
   if($protection.ReturnValue -eq 0 -and $conversion.ReturnValue -eq 0){
    $result.Protection=$protection.ProtectionStatus
    $result.Conversion=$conversion.ConversionStatus
   }
  }
 }catch{}
 $result|ConvertTo-Json -Compress`
	b, e := run(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NonInteractive", "-NoProfile", "-Command", script)
	var proof volumeProof
	if e != nil || json.Unmarshal(b, &proof) != nil {
		return Device{}, ErrProtectionUnknown
	}
	return proof.validate(removable)
}
