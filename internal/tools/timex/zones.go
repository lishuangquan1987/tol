package timex

import (
	"embed"
	"strings"
	"time"
)

// 常用时区数据从 Go 标准库的 zoneinfo.zip 提取后内嵌（每区 0.1–1.8 KB），
// 避免引入完整 time/tzdata（约 450 KB）导致 wasm 体积超出预算。
//
//go:embed tzdata/*
var tzFS embed.FS

// Zone 是一个可选时区。
type Zone struct {
	ID      string // IANA 时区 ID，如 Asia/Shanghai
	NameKey string // 本地化显示名 key
}

var zoneList = []Zone{
	{"Etc/UTC", "time.zone.utc"},
	{"Asia/Shanghai", "time.zone.shanghai"},
	{"Asia/Tokyo", "time.zone.tokyo"},
	{"Asia/Singapore", "time.zone.singapore"},
	{"Asia/Kolkata", "time.zone.kolkata"},
	{"Asia/Dubai", "time.zone.dubai"},
	{"Europe/London", "time.zone.london"},
	{"Europe/Berlin", "time.zone.berlin"},
	{"Europe/Moscow", "time.zone.moscow"},
	{"America/New_York", "time.zone.newyork"},
	{"America/Chicago", "time.zone.chicago"},
	{"America/Los_Angeles", "time.zone.losangeles"},
	{"Australia/Sydney", "time.zone.sydney"},
	{"Pacific/Auckland", "time.zone.auckland"},
}

// Zones 返回内置常用时区列表（UTC 在首位）。
func Zones() []Zone {
	out := make([]Zone, len(zoneList))
	copy(out, zoneList)
	return out
}

// LoadZone 加载内置时区（同时也能在 Web / wasm 环境下工作，不依赖系统 zoneinfo）。
func LoadZone(id string) (*time.Location, bool) {
	name := "tzdata/" + strings.ReplaceAll(id, "/", "_")
	data, err := tzFS.ReadFile(name)
	if err != nil {
		return nil, false
	}
	loc, err := time.LoadLocationFromTZData(id, data)
	if err != nil {
		return nil, false
	}
	return loc, true
}

// LocalZoneID 返回本地时区标识（用于显示）。
func LocalZoneID() string {
	name, _ := time.Now().Zone()
	if name == "" {
		return "Local"
	}
	return name
}
