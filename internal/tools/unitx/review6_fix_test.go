package unitx

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestUnitNonFiniteAndOverflowErrors(t *testing.T) {
	if got, err := Convert(0, "km", "mm", 1e308); err == nil {
		t.Fatalf("overflow conversion = %v, nil; want out-of-range error", got)
	} else {
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.unit.out_of_range" {
			t.Fatalf("overflow err = %v, want err.unit.out_of_range", err)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := Convert(0, "km", "mm", v)
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.unit.value" {
			t.Fatalf("Convert(%v) err = %v, want err.unit.value", v, err)
		}
		msg := ie.Localize(i18n.ZhHans)
		if strings.Contains(msg, "%q") || strings.Contains(msg, "%!") || !strings.Contains(msg, "NaN") && !strings.Contains(msg, "Inf") {
			t.Errorf("non-finite error rendered badly for %v: %q", v, msg)
		}
		en := ie.Localize(i18n.En)
		if strings.Contains(en, "%q") || !strings.Contains(strings.ToLower(en), "valid number") {
			t.Errorf("non-finite error EN rendered badly for %v: %q", v, en)
		}
	}
	if got, err := Convert(0, "km", "mm", 1000); err != nil || got != 1e9 {
		t.Fatalf("valid conversion = %v, %v", got, err)
	}
	// 临时单位换算同样在结果溢出时报错（而不是输出 +Inf）。
	cat := -1
	for i, c := range Categories() {
		if c.ID == "temperature" {
			cat = i
			break
		}
	}
	if cat >= 0 {
		if got, err := Convert(cat, "c", "f", 1e308); err == nil {
			t.Fatalf("temperature overflow = %v, nil", got)
		}
	}
}
