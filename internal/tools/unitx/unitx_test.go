package unitx

import "testing"

func TestConvert(t *testing.T) {
	cases := []struct {
		cat     int
		from    string
		to      string
		v, want float64
	}{
		{0, "m", "cm", 1, 100},
		{0, "km", "mi", 1, 0.621371192237334},
		{1, "kg", "jin", 1, 2},
		{1, "lb", "g", 1, 453.59237},
		{2, "c", "f", 0, 32},
		{2, "f", "c", 212, 100},
		{2, "c", "k", 0, 273.15},
		{3, "mb", "kb", 1, 1024},
		{4, "h", "min", 2, 120},
		{5, "ha", "m2", 1, 10000},
	}
	for _, c := range cases {
		got, err := Convert(c.cat, c.from, c.to, c.v)
		if err != nil {
			t.Fatalf("%v: %v", c, err)
		}
		diff := got - c.want
		if diff < 0 {
			diff = -diff
		}
		if diff > 1e-6*max(1, c.want) {
			t.Fatalf("%v: got %v", c, got)
		}
	}
	if _, err := Convert(0, "m", "kg", 1); err == nil {
		t.Fatal("cross-category should error")
	}
	if _, err := Convert(99, "m", "cm", 1); err == nil {
		t.Fatal("bad category should error")
	}
	res, err := ConvertAll(0, "m", 1)
	if err != nil || len(res) != len(Categories()[0].Units) {
		t.Fatalf("ConvertAll: %v %v", res, err)
	}
	if FormatValue(100.5) != "100.5" || FormatValue(0.000001) != "0.000001" || FormatValue(0) != "0" {
		t.Fatalf("format: %q %q %q", FormatValue(100.5), FormatValue(0.000001), FormatValue(0))
	}
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
