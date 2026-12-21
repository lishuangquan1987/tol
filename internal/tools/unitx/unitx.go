// Package unitx 提供常用单位换算：长度、重量、温度、数据存储、时间、面积。
package unitx

import (
	"math"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Unit 是一个单位；Factor 表示 1 单位等于多少基准单位（温度除外，走专用公式）。
type Unit struct {
	ID      string
	NameKey string
	Factor  float64
}

// Category 是一类单位。
type Category struct {
	ID      string
	NameKey string
	Temp    bool
	Units   []Unit
}

var categories = []Category{
	{
		ID: "length", NameKey: "unit.cat.length",
		Units: []Unit{
			{ID: "m", NameKey: "unit.len.m", Factor: 1},
			{ID: "km", NameKey: "unit.len.km", Factor: 1000},
			{ID: "cm", NameKey: "unit.len.cm", Factor: 0.01},
			{ID: "mm", NameKey: "unit.len.mm", Factor: 0.001},
			{ID: "mi", NameKey: "unit.len.mi", Factor: 1609.344},
			{ID: "yd", NameKey: "unit.len.yd", Factor: 0.9144},
			{ID: "ft", NameKey: "unit.len.ft", Factor: 0.3048},
			{ID: "in", NameKey: "unit.len.in", Factor: 0.0254},
			{ID: "nmi", NameKey: "unit.len.nmi", Factor: 1852},
		},
	},
	{
		ID: "weight", NameKey: "unit.cat.weight",
		Units: []Unit{
			{ID: "kg", NameKey: "unit.wt.kg", Factor: 1},
			{ID: "g", NameKey: "unit.wt.g", Factor: 0.001},
			{ID: "mg", NameKey: "unit.wt.mg", Factor: 1e-6},
			{ID: "t", NameKey: "unit.wt.t", Factor: 1000},
			{ID: "jin", NameKey: "unit.wt.jin", Factor: 0.5},
			{ID: "lb", NameKey: "unit.wt.lb", Factor: 0.45359237},
			{ID: "oz", NameKey: "unit.wt.oz", Factor: 0.028349523125},
		},
	},
	{
		ID: "temperature", NameKey: "unit.cat.temperature", Temp: true,
		Units: []Unit{
			{ID: "c", NameKey: "unit.temp.c"},
			{ID: "f", NameKey: "unit.temp.f"},
			{ID: "k", NameKey: "unit.temp.k"},
		},
	},
	{
		ID: "data", NameKey: "unit.cat.data",
		Units: []Unit{
			{ID: "bit", NameKey: "unit.data.bit", Factor: 0.125},
			{ID: "b", NameKey: "unit.data.b", Factor: 1},
			{ID: "kb", NameKey: "unit.data.kb", Factor: 1024},
			{ID: "mb", NameKey: "unit.data.mb", Factor: 1024 * 1024},
			{ID: "gb", NameKey: "unit.data.gb", Factor: 1024 * 1024 * 1024},
			{ID: "tb", NameKey: "unit.data.tb", Factor: 1024 * 1024 * 1024 * 1024},
		},
	},
	{
		ID: "time", NameKey: "unit.cat.time",
		Units: []Unit{
			{ID: "ms", NameKey: "unit.time.ms", Factor: 0.001},
			{ID: "s", NameKey: "unit.time.s", Factor: 1},
			{ID: "min", NameKey: "unit.time.min", Factor: 60},
			{ID: "h", NameKey: "unit.time.h", Factor: 3600},
			{ID: "day", NameKey: "unit.time.day", Factor: 86400},
			{ID: "week", NameKey: "unit.time.week", Factor: 604800},
		},
	},
	{
		ID: "area", NameKey: "unit.cat.area",
		Units: []Unit{
			{ID: "m2", NameKey: "unit.area.m2", Factor: 1},
			{ID: "km2", NameKey: "unit.area.km2", Factor: 1e6},
			{ID: "ha", NameKey: "unit.area.ha", Factor: 10000},
			{ID: "mu", NameKey: "unit.area.mu", Factor: 2000.0 / 3.0},
			{ID: "ft2", NameKey: "unit.area.ft2", Factor: 0.09290304},
			{ID: "acre", NameKey: "unit.area.acre", Factor: 4046.8564224},
		},
	},
}

// Categories 返回全部单位类别（副本）。
func Categories() []Category {
	out := make([]Category, len(categories))
	for i, c := range categories {
		out[i] = c
		out[i].Units = append([]Unit(nil), c.Units...)
	}
	return out
}

// Result 是换算到某一单位的结果。
type Result struct {
	Unit  Unit
	Value float64
}

func tempToC(id string, v float64) float64 {
	switch id {
	case "f":
		return (v - 32) * 5 / 9
	case "k":
		return v - 273.15
	default:
		return v
	}
}

func tempFromC(id string, v float64) float64 {
	switch id {
	case "f":
		return v*9/5 + 32
	case "k":
		return v + 273.15
	default:
		return v
	}
}

func findUnit(c Category, id string) (Unit, bool) {
	for _, u := range c.Units {
		if u.ID == id {
			return u, true
		}
	}
	return Unit{}, false
}

func convertIn(c Category, fromID, toID string, v float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, i18n.E("err.unit.value", strconv.FormatFloat(v, 'g', -1, 64))
	}
	from, ok := findUnit(c, fromID)
	if !ok {
		return 0, i18n.E("err.unit.unit", fromID)
	}
	to, ok := findUnit(c, toID)
	if !ok {
		return 0, i18n.E("err.unit.unit", toID)
	}
	var out float64
	if c.Temp {
		out = tempFromC(to.ID, tempToC(from.ID, v))
	} else {
		out = v * from.Factor / to.Factor
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return 0, i18n.E("err.unit.out_of_range")
	}
	return out, nil
}

// Convert 在同一类别内换算指定单位。
func Convert(catIdx int, fromID, toID string, v float64) (float64, error) {
	cats := Categories()
	if catIdx < 0 || catIdx >= len(cats) {
		return 0, i18n.E("err.unit.cat")
	}
	return convertIn(cats[catIdx], fromID, toID, v)
}

// ConvertAll 把数值换算为该类别下的所有单位（按单位列表顺序）。
func ConvertAll(catIdx int, fromID string, v float64) ([]Result, error) {
	cats := Categories()
	if catIdx < 0 || catIdx >= len(cats) {
		return nil, i18n.E("err.unit.cat")
	}
	c := cats[catIdx]
	from, ok := findUnit(c, fromID)
	if !ok {
		return nil, i18n.E("err.unit.unit", fromID)
	}
	out := make([]Result, 0, len(c.Units))
	for _, u := range c.Units {
		val, err := convertIn(c, from.ID, u.ID, v)
		if err != nil {
			return nil, err
		}
		out = append(out, Result{Unit: u, Value: val})
	}
	return out, nil
}

// FormatValue 把数值格式化为最多 6 位小数（去掉多余 0），极大 / 极小数用科学计数法。
func FormatValue(v float64) string {
	if v == 0 {
		return "0"
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	av := math.Abs(v)
	if av >= 1e15 || av < 1e-6 {
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
	s := strconv.FormatFloat(v, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "-0" {
		return "0"
	}
	return s
}
