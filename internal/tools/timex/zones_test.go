package timex

import (
	"testing"
	"time"
)

func TestZones(t *testing.T) {
	zones := Zones()
	if len(zones) < 10 {
		t.Fatalf("expected common zones, got %d", len(zones))
	}
	loc, ok := LoadZone("Asia/Shanghai")
	if !ok {
		t.Fatal("Asia/Shanghai missing")
	}
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := base.In(loc).Format("2006-01-02 15:04"); got != "2024-01-01 08:00" {
		t.Fatalf("shanghai=%s", got)
	}
	ny, ok := LoadZone("America/New_York")
	if !ok {
		t.Fatal("America/New_York missing")
	}
	winter := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2024, 7, 15, 12, 0, 0, 0, time.UTC)
	if got := winter.In(ny).Format("15:04 MST"); got != "07:00 EST" {
		t.Fatalf("ny winter=%s", got)
	}
	if got := summer.In(ny).Format("15:04 MST"); got != "08:00 EDT" {
		t.Fatalf("ny summer=%s", got)
	}
	if _, ok := LoadZone("Mars/Phobos"); ok {
		t.Fatal("unknown zone should fail")
	}
}
