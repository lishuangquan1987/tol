package escape

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestUnescapeLayers(t *testing.T) {
	// 三层：JSON 字符串 → 带转义的内容
	src := `"\"{\\\"a\\\":1}\""`
	layers := UnescapeLayers(src)
	if len(layers) < 2 {
		t.Fatalf("应至少解出两层，实际 %d：%q", len(layers), layers)
	}
	final := layers[len(layers)-1]
	if final != `{"a":1}` {
		t.Fatalf("最终结果 %q", final)
	}
}

func TestUnescapeLooseInput(t *testing.T) {
	layers := UnescapeLayers(`line1\nline2\t\"x\"`)
	if len(layers) != 1 {
		t.Fatalf("layers=%q", layers)
	}
	if layers[0] != "line1\nline2\t\"x\"" {
		t.Fatalf("got %q", layers[0])
	}
}

func TestNoEscapes(t *testing.T) {
	if l := UnescapeLayers("plain text"); len(l) != 0 {
		t.Fatalf("不应有变化：%q", l)
	}
}

func TestEscapeJSON(t *testing.T) {
	out := EscapeJSON("a\"b\n中文")
	if out != `"a\"b\n中文"` {
		t.Fatalf("got %s", out)
	}
}

func TestBase64RoundTrip(t *testing.T) {
	src := "hello 世界!"
	enc := Base64Encode(src, false)
	dec, err := Base64Decode(enc)
	if err != nil || dec != src {
		t.Fatalf("dec=%q err=%v", dec, err)
	}
	encU := Base64Encode(src, true)
	dec, err = Base64Decode(encU)
	if err != nil || dec != src {
		t.Fatalf("urlsafe dec=%q err=%v", dec, err)
	}
	// 无填充 + 换行
	if _, err := Base64Decode("aGVs\nbG8"); err != nil {
		t.Fatalf("应容忍换行与无填充：%v", err)
	}
	if _, err := Base64Decode("!!!not-base64!!!"); err == nil {
		t.Fatal("非法输入应报错")
	}
}

func TestLooksBase64(t *testing.T) {
	if !LooksBase64("eyJhIjoxfQ==") {
		t.Fatal("应识别为 Base64")
	}
	if LooksBase64("这是一段中文") {
		t.Fatal("中文不应识别为 Base64")
	}
	if LooksBase64("hello") {
		t.Fatal("太短不应识别")
	}
}

func TestURLAndHTML(t *testing.T) {
	enc := URLEncode("a b&c=中")
	if enc != "a+b%26c%3D%E4%B8%AD" {
		t.Fatalf("got %s", enc)
	}
	dec, err := URLDecode(enc)
	if err != nil || dec != "a b&c=中" {
		t.Fatalf("dec=%q err=%v", dec, err)
	}
	if HTMLUnescape(HTMLEscape(`<a href="x">&`)) != `<a href="x">&` {
		t.Fatal("HTML 转义还原失败")
	}
}

func TestGBKAndMojibake(t *testing.T) {
	orig := "你好，世界！tol"
	gbk, err := UTF8ToGBK(orig)
	if err != nil {
		t.Fatal(err)
	}
	if utf8.ValidString(gbk) && gbk != orig {
		t.Logf("note: gbk bytes happen to be valid utf8: %q", gbk)
	}
	back, err := GBKToUTF8(gbk)
	if err != nil {
		t.Fatal(err)
	}
	if back != orig {
		t.Fatalf("gbk roundtrip: got %q want %q", back, orig)
	}
	// UTF-8 字节被当作 GBK 解码得到的乱码
	mojibake, err := GBKToUTF8(orig) // 把 UTF-8 字节按 GBK 解码 → 典型乱码
	if err != nil {
		t.Fatal(err)
	}
	if fixed, changed := FixMojibake(mojibake); !changed || fixed != orig {
		t.Fatalf("fix gbk mojibake: got %q changed=%v (input %q)", fixed, changed, mojibake)
	}
	// Latin-1 乱码
	lat := []rune{}
	for _, b := range []byte(orig) {
		lat = append(lat, rune(b))
	}
	if fixed, changed := FixMojibake(string(lat)); !changed || fixed != orig {
		t.Fatalf("fix latin1 mojibake: got %q changed=%v", fixed, changed)
	}
	// 正常中文不应被误改
	if fixed, changed := FixMojibake(orig); changed || fixed != orig {
		t.Fatalf("normal chinese changed to %q", fixed)
	}
	if _, err := GBKToUTF8(""); err == nil {
		t.Fatal("empty gbk should error")
	}
}

func TestGBKInputAndDataURI(t *testing.T) {
	raw := []byte{0xc4, 0xe3, 0xba, 0xc3} // “你好”的 GBK 编码
	if out, err := DecodeGBKInput("c4e3bac3"); err != nil || out != "你好" {
		t.Fatalf("hex decode: %q %v", out, err)
	}
	if out, err := DecodeGBKInput("c4 e3 ba c3"); err != nil || out != "你好" {
		t.Fatalf("spaced hex decode: %q %v", out, err)
	}
	if out, err := DecodeGBKInput(base64.StdEncoding.EncodeToString(raw)); err != nil || out != "你好" {
		t.Fatalf("base64 decode: %q %v", out, err)
	}
	if out, err := Base64Decode("data:text/plain;base64,aGVsbG8="); err != nil || out != "hello" {
		t.Fatalf("data uri: %q %v", out, err)
	}
}

func TestURLComponentAndHexBase32(t *testing.T) {
	if got := URLEncodeComponent("a b+c"); got != "a%20b%2Bc" {
		t.Fatalf("component: %q", got)
	}
	if got, err := URLDecodeComponent("a%20b+c"); err != nil || got != "a b+c" {
		t.Fatalf("decode component: %q %v", got, err)
	}
	if got := Base64URLEncode("\xfb\xff"); strings.ContainsAny(got, "+/=") {
		t.Fatalf("urlsafe b64: %q", got)
	}
	if got := HexEncode("Hi"); got != "4869" {
		t.Fatalf("hex: %q", got)
	}
	if got, err := HexDecode("48 69"); err != nil || got != "Hi" {
		t.Fatalf("hex decode: %q %v", got, err)
	}
	if _, err := HexDecode("zz"); err == nil {
		t.Fatal("bad hex should error")
	}
	enc := Base32Encode("hello world")
	if got, err := Base32Decode(strings.ToLower(enc)); err != nil || got != "hello world" {
		t.Fatalf("base32: %q %v", got, err)
	}
	if _, err := Base32Decode("!!!"); err == nil {
		t.Fatal("bad base32 should error")
	}
}

func TestDecodeGBKInputDoesNotMangleASCII(t *testing.T) {
	for _, s := range []string{"test", "abcd", "hello world", "foobar"} {
		got, err := DecodeGBKInput(s)
		if err != nil || got != s {
			t.Errorf("DecodeGBKInput(%q) = %q, %v; want unchanged", s, got, err)
		}
	}
	for _, s := range []string{"xOO6ww==", "xOO6ww"} {
		got, err := DecodeGBKInput(s)
		if err != nil || got != "你好" {
			t.Errorf("DecodeGBKInput(%q) = %q, %v; want 你好", s, got, err)
		}
	}
	if got, err := DecodeGBKInput("c4e3bac3"); err != nil || got != "你好" {
		t.Fatalf("hex decode = %q, %v", got, err)
	}
}
