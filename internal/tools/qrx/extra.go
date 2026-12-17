package qrx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// SVGColor 生成可指定前景/背景色的 SVG（便于适配暗色主题）。
// 传入空字符串时分别回退到 #000000 与 #ffffff。
func SVGColor(content, level, dark, light string) (string, error) {
	m, err := Matrix(content, level)
	if err != nil {
		return "", err
	}
	if !validHexColor(dark) {
		dark = "#000000"
	}
	if !validHexColor(light) {
		light = "#ffffff"
	}
	size := len(m)
	const scale = 8
	px := size * scale
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, px, px, size, size)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/>`, size, size, light)
	fmt.Fprintf(&b, `<path fill="%s" d="`, dark)
	for y, row := range m {
		for x, on := range row {
			if on {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

func validHexColor(s string) bool {
	if len(s) != 7 && len(s) != 4 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// EncodePNG 生成二维码 PNG。size 为期望的边像素（0 时取矩阵边长 × 8，至少 256）；
// logo 非空时在中心叠加带圆角白底的 Logo（建议配合 H 级纠错）。
func EncodePNG(content, level string, size int, logo []byte) ([]byte, error) {
	m, err := Matrix(content, level)
	if err != nil {
		return nil, err
	}
	n := len(m)
	if size <= 0 {
		size = n * 8
		if size < 256 {
			size = 256
		}
	}
	if size > 4096 {
		size = 4096
	}
	scale := size / n
	if scale < 1 {
		scale = 1
	}
	dim := n * scale
	img := image.NewRGBA(image.Rect(0, 0, dim, dim))
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{0, 0, 0, 255}
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y, row := range m {
		for x, on := range row {
			if !on {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(x*scale+dx, y*scale+dy, black)
				}
			}
		}
	}
	if len(logo) > 0 {
		src, _, err := image.Decode(bytes.NewReader(logo))
		if err != nil {
			return nil, i18n.E("err.qr.logo_decode", err)
		}
		if err := drawLogo(img, src, white); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, i18n.E("err.image.encode", err)
	}
	return buf.Bytes(), nil
}

// drawLogo 在二维码中心绘制圆形白底与覆盖其上的 Logo。
func drawLogo(dst *image.RGBA, src image.Image, bg color.RGBA) error {
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	side := w / 5
	if side < 8 {
		side = 8
	}
	cx, cy := w/2, h/2
	radius := side / 2
	// 白底圆角底板（用圆形近似）
	for y := cy - radius - 2; y <= cy+radius+2; y++ {
		for x := cx - radius - 2; x <= cx+radius+2; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= (radius+2)*(radius+2) {
				dst.SetRGBA(x, y, bg)
			}
		}
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == 0 || sh == 0 {
		return i18n.E("err.qr.logo_decode", "empty image")
	}
	crop := sw
	if sh < crop {
		crop = sh
	}
	ox := sb.Min.X + (sw-crop)/2
	oy := sb.Min.Y + (sh-crop)/2
	for y := -radius; y < radius; y++ {
		for x := -radius; x < radius; x++ {
			if x*x+y*y > radius*radius {
				continue
			}
			sx := ox + (x+radius)*crop/(2*radius)
			sy := oy + (y+radius)*crop/(2*radius)
			r, g, bl, a := src.At(sx, sy).RGBA()
			if a == 0 {
				continue
			}
			// 预乘 alpha 源图直接覆盖在白色底板上
			px := image.RGBA{
				Pix: []uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255},
			}
			_ = px
			dst.SetRGBA(cx+x, cy+y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255})
		}
	}
	return nil
}

// TemplateFields 是二维码模板的输入字段（按模板取用相关字段）。
type TemplateFields struct {
	SSID     string
	Password string
	Auth     string // WPA / WEP / nopass
	Hidden   bool
	Name     string
	Org      string
	Title    string
	Phone    string
	Email    string
	Address  string
	URL      string
	Note     string
	Number   string
	Message  string
	Lat      string
	Lng      string
}

// Template 按模板类型生成二维码内容。
// 支持的 kind：text / url / wifi / vcard / sms / geo / email / tel。
func Template(kind string, f TemplateFields) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "text":
		if strings.TrimSpace(f.Message) == "" {
			return "", i18n.E("err.qr.empty")
		}
		return f.Message, nil
	case "url":
		u := strings.TrimSpace(f.URL)
		if u == "" {
			return "", i18n.E("err.qr.empty")
		}
		return u, nil
	case "wifi":
		if strings.TrimSpace(f.SSID) == "" {
			return "", i18n.E("err.qr.empty")
		}
		auth := strings.TrimSpace(f.Auth)
		if auth == "" {
			auth = "WPA"
		}
		var b strings.Builder
		b.WriteString("WIFI:T:" + wifiEscape(auth) + ";S:" + wifiEscape(f.SSID) + ";")
		if !strings.EqualFold(auth, "nopass") {
			b.WriteString("P:" + wifiEscape(f.Password) + ";")
		}
		if f.Hidden {
			b.WriteString("H:true;")
		}
		b.WriteString(";")
		return b.String(), nil
	case "vcard":
		if strings.TrimSpace(f.Name) == "" && strings.TrimSpace(f.Phone) == "" && strings.TrimSpace(f.Email) == "" {
			return "", i18n.E("err.qr.empty")
		}
		var b strings.Builder
		b.WriteString("BEGIN:VCARD\r\nVERSION:3.0\r\n")
		b.WriteString("N:" + vcardEscape(f.Name) + "\r\n")
		b.WriteString("FN:" + vcardEscape(f.Name) + "\r\n")
		if f.Org != "" {
			b.WriteString("ORG:" + vcardEscape(f.Org) + "\r\n")
		}
		if f.Title != "" {
			b.WriteString("TITLE:" + vcardEscape(f.Title) + "\r\n")
		}
		if f.Phone != "" {
			b.WriteString("TEL;TYPE=CELL:" + vcardEscape(f.Phone) + "\r\n")
		}
		if f.Email != "" {
			b.WriteString("EMAIL:" + vcardEscape(f.Email) + "\r\n")
		}
		if f.Address != "" {
			b.WriteString("ADR;TYPE=WORK:;;" + vcardEscape(f.Address) + "\r\n")
		}
		if f.URL != "" {
			b.WriteString("URL:" + f.URL + "\r\n")
		}
		if f.Note != "" {
			b.WriteString("NOTE:" + vcardEscape(f.Note) + "\r\n")
		}
		b.WriteString("END:VCARD")
		return b.String(), nil
	case "sms":
		if strings.TrimSpace(f.Number) == "" {
			return "", i18n.E("err.qr.empty")
		}
		if f.Message == "" {
			return "SMSTO:" + f.Number, nil
		}
		return "SMSTO:" + f.Number + ":" + f.Message, nil
	case "geo":
		lat, lng := strings.TrimSpace(f.Lat), strings.TrimSpace(f.Lng)
		if lat == "" || lng == "" {
			return "", i18n.E("err.qr.empty")
		}
		return "geo:" + lat + "," + lng + "?q=" + lat + "," + lng, nil
	case "email":
		if strings.TrimSpace(f.Email) == "" {
			return "", i18n.E("err.qr.empty")
		}
		u := "mailto:" + f.Email
		var q []string
		if f.Message != "" {
			q = append(q, "subject="+queryEscape(f.Message))
		}
		if f.Note != "" {
			q = append(q, "body="+queryEscape(f.Note))
		}
		if len(q) > 0 {
			u += "?" + strings.Join(q, "&")
		}
		return u, nil
	case "tel":
		if strings.TrimSpace(f.Phone) == "" && strings.TrimSpace(f.Number) == "" {
			return "", i18n.E("err.qr.empty")
		}
		n := f.Phone
		if strings.TrimSpace(n) == "" {
			n = f.Number
		}
		return "tel:" + n, nil
	default:
		return "", i18n.E("err.qr.template", kind)
	}
}

func wifiEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(s)
}

func vcardEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}

func queryEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// BatchZIP 把多行内容逐行生成二维码 PNG 并打包为 zip（文件名 qr-001.png ...）；
// 空行跳过，最多 500 条。
func BatchZIP(contents []string, level string, size int, logo []byte) ([]byte, error) {
	var lines []string
	for _, l := range contents {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return nil, i18n.E("err.qr.empty")
	}
	if len(lines) > 500 {
		return nil, i18n.E("err.qr.batch_limit", len(lines))
	}
	if !utf8.ValidString(strings.Join(lines, "")) {
		return nil, i18n.E("err.qr.encode", "invalid utf-8")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, l := range lines {
		data, err := EncodePNG(l, level, size, logo)
		if err != nil {
			return nil, err
		}
		w, err := zw.Create(fmt.Sprintf("qr-%03d.png", i+1))
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
