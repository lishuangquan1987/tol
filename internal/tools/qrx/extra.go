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
// 颜色无效（或为空）时返回 err.qr.color，与 EncodePNGStyled 保持一致，不再静默回退。
func SVGColor(content, level, dark, light string) (string, error) {
	if !validHexColor(dark) {
		return "", i18n.E("err.qr.color", dark)
	}
	if !validHexColor(light) {
		return "", i18n.E("err.qr.color", light)
	}
	m, err := Matrix(content, level)
	if err != nil {
		return "", err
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

// hexToRGBA 解析 #rgb 或 #rrggbb（大小写均可），透明通道固定为 255。
func hexToRGBA(v string) (color.RGBA, bool) {
	if !validHexColor(v) {
		return color.RGBA{}, false
	}
	digit := func(c byte) uint8 {
		switch {
		case c >= '0' && c <= '9':
			return c - '0'
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10
		default:
			return c - 'A' + 10
		}
	}
	if len(v) == 4 {
		return color.RGBA{R: digit(v[1]) * 17, G: digit(v[2]) * 17, B: digit(v[3]) * 17, A: 255}, true
	}
	return color.RGBA{
		R: digit(v[1])<<4 | digit(v[2]),
		G: digit(v[3])<<4 | digit(v[4]),
		B: digit(v[5])<<4 | digit(v[6]),
		A: 255,
	}, true
}

// EncodePNG 生成二维码 PNG。size 为期望的边像素（0 时取矩阵边长 × 8，至少 256）；
// logo 非空时在中心叠加带圆角白底的 Logo（建议配合 H 级纠错）。
func EncodePNG(content, level string, size int, logo []byte) ([]byte, error) {
	return encodePNG(content, level, size, logo, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255})
}

// EncodePNGStyled 与 EncodePNG 相同，但可指定前景 / 背景色（#rgb 或 #rrggbb）。
// 颜色无效时返回 err.qr.color 错误。
func EncodePNGStyled(content, level string, size int, logo []byte, dark, light string) ([]byte, error) {
	d, ok := hexToRGBA(dark)
	if !ok {
		return nil, i18n.E("err.qr.color", dark)
	}
	l, ok := hexToRGBA(light)
	if !ok {
		return nil, i18n.E("err.qr.color", light)
	}
	return encodePNG(content, level, size, logo, d, l)
}

const (
	// MaxLogoBytes 是二维码 Logo 图片允许的最大字节数（2 MiB）。
	MaxLogoBytes = 2 << 20
	// MaxLogoPixels 是 Logo 图片完整解码前允许的最大像素数（400 万）。
	MaxLogoPixels = 4_000_000
)

// decodeLogo 在完整解码前校验 Logo 大小与像素预算，避免超大 Logo 图片耗尽内存。
func decodeLogo(logo []byte) (image.Image, error) {
	if len(logo) > MaxLogoBytes {
		return nil, i18n.E("err.qr.logo_too_large", len(logo), MaxLogoBytes>>20)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(logo))
	if err != nil {
		return nil, i18n.E("err.qr.logo_decode", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, i18n.E("err.qr.logo_decode", "invalid image dimensions")
	}
	// 用除法比较避免极端宽高相乘时 int64 溢出绕过预算。
	if cfg.Width > MaxLogoPixels/cfg.Height {
		return nil, i18n.E("err.qr.logo_pixels", cfg.Width, cfg.Height, MaxLogoPixels/1_000_000)
	}
	src, _, err := image.Decode(bytes.NewReader(logo))
	if err != nil {
		return nil, i18n.E("err.qr.logo_decode", err)
	}
	return src, nil
}

// logoDecodeHook 仅供包内测试统计 Logo 完整解码次数；生产路径为 nil。
var logoDecodeHook func()

// logoSample 是某目标半径下按 drawLogo 相同映射预采样的 Logo 中心正方形
// （行主序，(2*radius)×(2*radius)）；RGBA 为源图 RGBA() 的预乘 16 位值。
type logoSample struct {
	radius int
	rgba   []color.RGBA64
}

// logoSource 封装一次解码后的 Logo，并按目标半径缓存预缩放采样结果。
// 批量导出时每张二维码共享同一个 logoSource，避免每行重复解码 / 重采样 Logo。
type logoSource struct {
	src     image.Image
	samples map[int]*logoSample
}

// newLogoSource 校验并完整解码一次 Logo；后续 encode / draw 复用解码结果。
func newLogoSource(logo []byte) (*logoSource, error) {
	src, err := decodeLogo(logo)
	if err != nil {
		return nil, err
	}
	if logoDecodeHook != nil {
		logoDecodeHook()
	}
	return &logoSource{src: src}, nil
}

// sample 返回目标半径对应的预采样缓存；同一半径只采样一次。
func (l *logoSource) sample(radius int) (*logoSample, error) {
	if l == nil {
		return nil, i18n.E("err.qr.logo_decode", "empty image")
	}
	if s, ok := l.samples[radius]; ok {
		return s, nil
	}
	sb := l.src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == 0 || sh == 0 {
		return nil, i18n.E("err.qr.logo_decode", "empty image")
	}
	crop := sw
	if sh < crop {
		crop = sh
	}
	ox := sb.Min.X + (sw-crop)/2
	oy := sb.Min.Y + (sh-crop)/2
	side := 2 * radius
	rgba := make([]color.RGBA64, side*side)
	// 与 drawLogo 完全相同的源坐标映射；圆外像素不采样（保持零值，绘制时跳过）。
	for y := -radius; y < radius; y++ {
		for x := -radius; x < radius; x++ {
			if x*x+y*y > radius*radius {
				continue
			}
			sx := ox + (x+radius)*crop/side
			sy := oy + (y+radius)*crop/side
			r, g, b, a := l.src.At(sx, sy).RGBA()
			rgba[(y+radius)*side+(x+radius)] = color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
		}
	}
	s := &logoSample{radius: radius, rgba: rgba}
	if l.samples == nil {
		l.samples = map[int]*logoSample{}
	}
	l.samples[radius] = s
	return s, nil
}

// logoRadius 由二维码位图边长计算 drawLogo 使用的 Logo 半径。
func logoRadius(w int) int {
	side := w / 5
	if side < 8 {
		side = 8
	}
	return side / 2
}

// encodePNG 是单张入口：每次调用校验并解码一次 Logo，然后复用同一 encode 路径。
func encodePNG(content, level string, size int, logo []byte, dark, light color.RGBA) ([]byte, error) {
	var ls *logoSource
	if len(logo) > 0 {
		var err error
		ls, err = newLogoSource(logo)
		if err != nil {
			return nil, err
		}
	}
	return encodePNGWithLogo(content, level, size, ls, dark, light)
}

// encodePNGWithLogo 用已解码（可按需缓存预缩放采样）的 Logo 生成一张二维码 PNG。
func encodePNGWithLogo(content, level string, size int, logo *logoSource, dark, light color.RGBA) ([]byte, error) {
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
	for y := 0; y < dim; y++ {
		for x := 0; x < dim; x++ {
			img.SetRGBA(x, y, light)
		}
	}
	for y, row := range m {
		for x, on := range row {
			if !on {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(x*scale+dx, y*scale+dy, dark)
				}
			}
		}
	}
	if logo != nil {
		sample, err := logo.sample(logoRadius(dim))
		if err != nil {
			return nil, err
		}
		drawLogoSample(img, sample, color.RGBA{255, 255, 255, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, i18n.E("err.image.encode", err)
	}
	return buf.Bytes(), nil
}

// drawLogoSample 把预采样 Logo 合成到二维码中心：先画白色圆形底板，再绘制圆内
// 不透明像素（源图 RGBA 预乘 alpha 与白色底板合成）。
func drawLogoSample(dst *image.RGBA, s *logoSample, bg color.RGBA) {
	if s == nil {
		return
	}
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	cx, cy := w/2, h/2
	radius := s.radius
	side := 2 * radius
	// 白底圆角底板（用圆形近似）
	for y := cy - radius - 2; y <= cy+radius+2; y++ {
		for x := cx - radius - 2; x <= cx+radius+2; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= (radius+2)*(radius+2) {
				dst.SetRGBA(x, y, bg)
			}
		}
	}
	for y := -radius; y < radius; y++ {
		for x := -radius; x < radius; x++ {
			if x*x+y*y > radius*radius {
				continue
			}
			p := s.rgba[(y+radius)*side+(x+radius)]
			if p.A == 0 {
				continue
			}
			// 源图 RGBA() 为预乘 alpha；与白色底板合成后输出不透明像素。
			inv := uint32(65535) - uint32(p.A)
			dst.SetRGBA(cx+x, cy+y, color.RGBA{
				R: uint8((uint32(p.R) + inv) / 257),
				G: uint8((uint32(p.G) + inv) / 257),
				B: uint8((uint32(p.B) + inv) / 257),
				A: 255,
			})
		}
	}
}

// drawLogo 在二维码中心绘制圆形白底与覆盖其上的 Logo。
func drawLogo(dst *image.RGBA, src image.Image, bg color.RGBA) error {
	if src == nil {
		return i18n.E("err.qr.logo_decode", "empty image")
	}
	ls := &logoSource{src: src}
	sample, err := ls.sample(logoRadius(dst.Bounds().Dx()))
	if err != nil {
		return err
	}
	drawLogoSample(dst, sample, bg)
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
func ValidTemplateKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "text", "url", "wifi", "vcard", "sms", "geo", "email", "tel":
		return true
	}
	return false
}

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

// batchLines 规范化批量导出的输入行：跳过空行，校验非空、500 条上限与 UTF-8。
func batchLines(contents []string) ([]string, error) {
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
	return lines, nil
}

// BatchZIP 把多行内容逐行生成二维码 PNG 并打包为 zip（文件名 qr-001.png ...）；
// 空行跳过，最多 500 条。Logo 只校验 / 解码一次，并按目标尺寸缓存预缩放结果，
// 供每张二维码复用（不会每行重复解码同一个 Logo）。
func BatchZIP(contents []string, level string, size int, logo []byte) ([]byte, error) {
	lines, err := batchLines(contents)
	if err != nil {
		return nil, err
	}
	return batchZIPLines(lines, logo, func(content string, ls *logoSource) ([]byte, error) {
		return encodePNGWithLogo(content, level, size, ls, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255})
	})
}

// BatchZIPStyled 与 BatchZIP 相同，但逐张使用指定的前景 / 背景色，保证批量导出
// 与页面实时预览的配色一致。错误优先级与旧实现一致：先校验批量行（空 / 超 500 /
// 非法 UTF-8），再校验颜色，最后才解码 Logo；合法行 + 非法颜色仍报 err.qr.color。
func BatchZIPStyled(contents []string, level string, size int, logo []byte, dark, light string) ([]byte, error) {
	lines, err := batchLines(contents)
	if err != nil {
		return nil, err
	}
	d, ok := hexToRGBA(dark)
	if !ok {
		return nil, i18n.E("err.qr.color", dark)
	}
	l, ok := hexToRGBA(light)
	if !ok {
		return nil, i18n.E("err.qr.color", light)
	}
	return batchZIPLines(lines, logo, func(content string, ls *logoSource) ([]byte, error) {
		return encodePNGWithLogo(content, level, size, ls, d, l)
	})
}

// batchZIPWithLogo 保留旧签名（先校验批量行），供兼容调用。
func batchZIPWithLogo(contents []string, logo []byte, encode func(string, *logoSource) ([]byte, error)) ([]byte, error) {
	lines, err := batchLines(contents)
	if err != nil {
		return nil, err
	}
	return batchZIPLines(lines, logo, encode)
}

// batchZIPLines 用已校验的批量行生成 ZIP：Logo 只解码一次，每行复用同一个
// logoSource 及其按目标半径缓存的预缩放采样。
func batchZIPLines(lines []string, logo []byte, encode func(string, *logoSource) ([]byte, error)) ([]byte, error) {
	var ls *logoSource
	var err error
	if len(logo) > 0 {
		ls, err = newLogoSource(logo)
		if err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, l := range lines {
		data, err := encode(l, ls)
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

// batchZIP 保留旧签名（逐行回调编码、不缓存 Logo），供既有包内调用兼容。
func batchZIP(contents []string, encode func(string) ([]byte, error)) ([]byte, error) {
	lines, err := batchLines(contents)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, l := range lines {
		data, err := encode(l)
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
