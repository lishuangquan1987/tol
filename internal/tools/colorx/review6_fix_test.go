package colorx

import (
	"errors"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestColorRejectsNonFiniteComponents(t *testing.T) {
	for _, in := range []string{
		"rgb(NaN, 0, 0)",
		"rgb(Inf, 0, 0)",
		"rgb(0, -Inf, 0)",
		"hsl(NaN, 50%, 50%)",
		"hsl(Inf, 100%, 50%)",
		"hsv(NaN, 100%, 100%)",
		"cmyk(NaN, 0%, 0%, 0%)",
		"cmyk(0%, 0%, 0%, Infinity)",
	} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %+v, nil; want localized parse error", in, got)
			continue
		} else {
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.color.parse" {
				t.Errorf("Parse(%q) err=%v, want err.color.parse", in, err)
			}
		}
	}
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"#ff0000", "#FF0000"},
		{"rgb(255, 0, 0)", "#FF0000"},
		{"hsl(120, 100%, 50%)", "#00FF00"},
		{"hsv(240, 100%, 100%)", "#0000FF"},
		{"cmyk(0%, 100%, 100%, 0%)", "#FF0000"},
	} {
		if got, err := Parse(tc.in); err != nil || got.Hex() != tc.want {
			t.Errorf("valid Parse(%q) = %+v, %v; want %s", tc.in, got, err, tc.want)
		}
	}
}
