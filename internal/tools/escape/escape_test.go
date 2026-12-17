package escape

import (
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
