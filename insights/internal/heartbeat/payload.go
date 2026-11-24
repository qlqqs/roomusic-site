// Package heartbeat 解码并校验 ROOMusic 实例发来的匿名心跳；格式约定见 docs/heartbeat.md。
package heartbeat

import (
	"errors"
	"regexp"
	"slices"
)

const (
	Version       = 3
	DevVersion    = "dev"
	MaxBytes      = 4 << 10
	Zero          = "0"
	One           = "1"
	TwoToFive     = "2-5"
	SixPlus       = "6+"
	OneTo999      = "1-999"
	OneTo10k      = "1k-10k"
	TenTo50k      = "10k-50k"
	FiftyKPlus    = "50k+"
	SixTo20       = "6-20"
	TwentyOnePlus = "21+"
)

const (
	castSchema    = 2
	airplaySchema = 3
)

type Payload struct {
	Schema     int      `json:"schema"`
	InstanceID string   `json:"instance_id"`
	Version    string   `json:"version"`
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	Container  bool     `json:"container"`
	Library    Library  `json:"library"`
	Members    string   `json:"members"`
	Features   Features `json:"features"`
	Devices30d Devices  `json:"devices_30d"`
}

type Library struct {
	Tracks   string `json:"tracks"`
	Releases string `json:"releases"`
}

type Features struct {
	AutoCuration  bool   `json:"auto_curation"`
	StewardModel  bool   `json:"steward_model"`
	MCPToken      bool   `json:"mcp_token"`
	LANDevices    bool   `json:"lan_devices"`
	DSP           bool   `json:"dsp"`
	ScheduledScan bool   `json:"scheduled_scan"`
	Plugins       string `json:"plugins"`
}

type Devices struct {
	Browser string `json:"browser"`
	UPnP    string `json:"upnp"`
	Cast    string `json:"cast,omitempty"`
	Airplay string `json:"airplay,omitempty"`
}

var ErrInvalid = errors.New("心跳格式无效")

func (p Payload) Validate() error {
	library := []string{Zero, OneTo999, OneTo10k, TenTo50k, FiftyKPlus}
	small := []string{Zero, One, TwoToFive, SixPlus}
	if p.Schema < 1 || p.Schema > Version {
		return ErrInvalid
	}
	cast, airplay := p.Devices30d.Cast, p.Devices30d.Airplay
	if (p.Schema < castSchema && cast != "") ||
		(p.Schema >= castSchema && !slices.Contains(small, cast)) ||
		(p.Schema < airplaySchema && airplay != "") ||
		(p.Schema >= airplaySchema && !slices.Contains(small, airplay)) {
		return ErrInvalid
	}
	if !validUUID(p.InstanceID) ||
		len(p.Version) > 64 || (p.Version != DevVersion && !validVersion(p.Version)) ||
		p.OS != "linux" || (p.Arch != "amd64" && p.Arch != "arm64") ||
		!slices.Contains(library, p.Library.Tracks) || !slices.Contains(library, p.Library.Releases) ||
		!slices.Contains([]string{One, TwoToFive, SixTo20, TwentyOnePlus}, p.Members) ||
		!slices.Contains(small, p.Features.Plugins) || !slices.Contains(small, p.Devices30d.Browser) || !slices.Contains(small, p.Devices30d.UPnP) {
		return ErrInvalid
	}
	return nil
}

var versionPattern = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

func validVersion(value string) bool { return versionPattern.MatchString(value) }

// validUUID 报告 value 是否具有 UUID 文本的形状：8-4-4-4-12 的十六进制，大小写均可。
func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index := 0; index < len(value); index++ {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if value[index] != '-' {
				return false
			}
			continue
		}
		character := value[index]
		if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}
