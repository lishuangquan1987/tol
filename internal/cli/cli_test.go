package cli

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

func captureCLIStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	f, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = f
	defer func() { os.Stdout = old }()
	callErr := fn()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data), callErr
}

func TestParseArgsBooleanFlagDoesNotConsumePositional(t *testing.T) {
	p := parseArgs([]string{"image", "in.png", "--favicon", "out.ico"})
	if !p.bools["favicon"] {
		t.Fatalf("favicon should be boolean true: %+v", p)
	}
	if strings.Join(p.pos, ",") != "image,in.png,out.ico" {
		t.Fatalf("positional = %v", p.pos)
	}
	if _, ok := p.flags["favicon"]; ok {
		t.Fatalf("favicon should not be in flags: %v", p.flags)
	}
	// --key=value 与布尔等号写法
	p = parseArgs([]string{"--sort=true", "--favicon=false", "-n=5"})
	if !p.bools["sort"] || p.bools["favicon"] || p.flags["n"] != "5" {
		t.Fatalf("equals parsing = %+v", p)
	}
}

func TestParseArgsNegativeValueAndTerminator(t *testing.T) {
	p := parseArgs([]string{"mock", "--seed", "-1", "-n", "3", "--", "-literal"})
	if p.flags["seed"] != "-1" || p.flags["n"] != "3" {
		t.Fatalf("flags = %v", p.flags)
	}
	if strings.Join(p.pos, ",") != "mock,-literal" {
		t.Fatalf("pos = %v", p.pos)
	}
	seed, err := p.int64Flag("seed", 42)
	if err != nil || seed != -1 {
		t.Fatalf("seed = %d, %v", seed, err)
	}
}

func TestNumericFlagValidation(t *testing.T) {
	tmp := t.TempDir()
	out := filepath.Join(tmp, "out.json")
	// 负 seed 正常生成
	if err := cmdMock([]string{"--seed", "-1", "-n", "1", "-o", out}); err != nil {
		t.Fatalf("negative seed should work: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
		t.Fatalf("mock output missing: %v", err)
	}
	// 非法数字 / 缺值 / 越界均报错，不静默回落默认值
	for _, args := range [][]string{
		{"-n", "abc"},
		{"-n"},
		{"-seed", "xyz"},
		{"-n", "0"},
		{"-n", "1001"},
	} {
		if err := cmdMock(args); err == nil {
			t.Errorf("cmdMock(%v) should error", args)
		}
	}
	p := parseArgs([]string{"-n", "abc"})
	if _, err := p.intFlag("n", 10); err == nil {
		t.Fatal("intFlag should reject non-integer")
	}
}

func TestImageAndQRFlagValidation(t *testing.T) {
	tmp := t.TempDir()
	in := filepath.Join(tmp, "in.png")
	if err := os.WriteFile(in, imgx.Sample(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-i", in, "-q", "abc"},
		{"-i", in, "-q", "0"},
		{"-i", in, "-q", "101"},
		{"-i", in, "-w", "-1"},
		{"-i", in, "-h", "xyz"},
	} {
		if err := cmdImage(args); err == nil {
			t.Errorf("cmdImage(%v) should error", args)
		}
	}
	// 非法 -w 即使拼在 --favicon 之后也应被发现
	if err := cmdImage([]string{"-i", in, "--favicon", "-w", "xyz"}); err == nil {
		t.Fatal("image with invalid -w after boolean flag should error")
	}
	for _, args := range [][]string{
		{"encode", "hi", "-size", "abc"},
		{"encode", "hi", "-size", "0"},
		{"encode", "hi", "-size", "5000"},
	} {
		if err := cmdQR(args); err == nil {
			t.Errorf("cmdQR(%v) should error", args)
		}
	}
	// 合法参数可正常编码
	out := filepath.Join(tmp, "q.png")
	if err := cmdQR([]string{"encode", "hi", "-size", "256", "-o", out}); err != nil {
		t.Fatalf("valid qr encode failed: %v", err)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		t.Fatalf("qr output missing: %v", err)
	}
}

func TestParseArgsOnlineFlagDoesNotConsumeHash(t *testing.T) {
	const hash = "5d41402abc4b2a76b9719d911017c592"
	// -online 是布尔开关：不能把紧随其后的 <md5> 吞成它的取值。
	p := parseArgs([]string{"crack", "-online", hash})
	if !p.bools["online"] {
		t.Fatalf("-online should be a boolean flag: %+v", p)
	}
	if _, ok := p.flags["online"]; ok {
		t.Fatalf("-online must not be stored as a value flag: %v", p.flags)
	}
	if strings.Join(p.pos, ",") != "crack,"+hash {
		t.Fatalf("positional = %v, want crack + hash", p.pos)
	}
	// -online 与 -h 组合
	p = parseArgs([]string{"-online", "-h", hash})
	if !p.bools["online"] || p.flags["h"] != hash {
		t.Fatalf("online + -h parse = %+v", p)
	}
	// --online=false 等号写法仍是布尔
	p = parseArgs([]string{"--online=false", hash})
	if p.bools["online"] || strings.Join(p.pos, ",") != hash {
		t.Fatalf("online=false parse = %+v", p)
	}
}

func TestHashCrackOnlineUsesDesktopKey(t *testing.T) {
	origLookup, origKey := lookupMD5, md5DecryptKey
	t.Cleanup(func() { lookupMD5, md5DecryptKey = origLookup, origKey })

	var gotHash, gotKey string
	called := 0
	lookupMD5 = func(hash, key string) ([]platform.MD5Result, error) {
		called++
		gotHash, gotKey = hash, key
		return []platform.MD5Result{{Provider: "md5decrypt.net", Plaintext: "hello", Found: true}}, nil
	}
	md5DecryptKey = func() string { return "  saved-key  " }

	const hash = "5d41402abc4b2a76b9719d911017c592"
	// 完整路径：tol hash crack -online -h <md5>（Run 会把 args[1:] 交给 cmdHash）。
	if err := cmdHash([]string{"crack", "-online", "-h", hash}); err != nil {
		t.Fatalf("hash crack online -h: %v", err)
	}
	if called != 1 || gotHash != hash || gotKey != "saved-key" {
		t.Fatalf("lookup args = count=%d hash=%q key=%q, want hash %q and trimmed saved key", called, gotHash, gotKey, hash)
	}
	// 位置参数写法：tol hash crack -online <md5>
	called = 0
	if err := cmdHash([]string{"crack", "-online", hash}); err != nil {
		t.Fatalf("hash crack online positional: %v", err)
	}
	if called != 1 || gotHash != hash || gotKey != "saved-key" {
		t.Fatalf("positional lookup args = count=%d hash=%q key=%q", called, gotHash, gotKey)
	}
	// 无 key：仍调用 LookupMD5（由平台层跳过 md5decrypt，其余两个免 key 渠道继续）。
	md5DecryptKey = func() string { return "   " }
	called, gotKey = 0, "unset"
	if err := cmdHash([]string{"crack", "-online", hash}); err != nil {
		t.Fatalf("hash crack online without key: %v", err)
	}
	if called != 1 || gotKey != "" {
		t.Fatalf("no-key lookup = count=%d key=%q, want empty key", called, gotKey)
	}
}

func TestHashCrackMissingTargetStillErrors(t *testing.T) {
	origLookup, origKey := lookupMD5, md5DecryptKey
	t.Cleanup(func() { lookupMD5, md5DecryptKey = origLookup, origKey })
	called := false
	lookupMD5 = func(hash, key string) ([]platform.MD5Result, error) {
		called = true
		return nil, nil
	}
	md5DecryptKey = func() string { return "" }
	if err := cmdHash([]string{"crack", "-online"}); err == nil {
		t.Fatal("hash crack -online without target should error")
	}
	if called {
		t.Fatal("lookup should not be called without target")
	}
}

func TestGithubSearchFlagValidation(t *testing.T) {
	// 非法 / 越界 / 缺值必须在发网络请求前报错，不能静默回退默认条数。
	for _, args := range [][]string{
		{"search", "tol", "-n", "abc"},
		{"search", "tol", "-n"},
		{"search", "tol", "-n", "0"},
		{"search", "tol", "-n", "101"},
		{"search", "tol", "-n", "-1"},
	} {
		p := parseArgs(args)
		if err := cmdGithubSearch(p); err == nil {
			t.Errorf("cmdGithubSearch(%v) should error", args)
		}
	}
	// 合法范围由 intFlag + rangeFlag 接受（这里只验证解析层，不发请求）。
	for _, raw := range []string{"1", "10", "100"} {
		p := parseArgs([]string{"search", "tol", "-n", raw})
		n, err := p.intFlag("n", 10)
		if err != nil {
			t.Fatalf("intFlag(%q): %v", raw, err)
		}
		if err := rangeFlag("n", n, 1, 100); err != nil {
			t.Fatalf("rangeFlag(%q): %v", raw, err)
		}
	}
	// 缺省为 10
	if n, err := parseArgs([]string{"search", "tol"}).intFlag("n", 10); err != nil || n != 10 {
		t.Fatalf("default -n = %d, %v; want 10", n, err)
	}
}

func TestTruncateDescRuneSafe(t *testing.T) {
	if got := truncateDesc("short", 60); got != "short" {
		t.Fatalf("short desc = %q", got)
	}
	sixty := strings.Repeat("a", 60)
	if got := truncateDesc(sixty, 60); got != sixty {
		t.Fatalf("60 ascii should be unchanged, got %q", got)
	}
	if got := truncateDesc(sixty+"b", 60); got != sixty+"…" {
		t.Fatalf("61 ascii = %q", got)
	}
	// 中文 70 个字符：不能按字节截断成非法 UTF-8，也不能少数 / 多数字符。
	cn := strings.Repeat("中", 70)
	got := truncateDesc(cn, 60)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != 61 {
		t.Fatalf("cn truncation rune len = %d (suffix ok=%v)", len([]rune(got)), strings.HasSuffix(got, "…"))
	}
	if got != strings.Repeat("中", 60)+"…" {
		t.Fatalf("cn truncation content wrong: %q", got)
	}
	for _, r := range got {
		if r == '\uFFFD' {
			t.Fatalf("truncation produced replacement rune: %q", got)
		}
	}
	// 混合 emoji / 中文 / ASCII
	mixed := "TOL🚀" + strings.Repeat("测", 70)
	m := truncateDesc(mixed, 60)
	if len([]rune(m)) != 61 || !strings.HasSuffix(m, "…") {
		t.Fatalf("mixed truncation rune len = %d", len([]rune(m)))
	}
	if !strings.HasPrefix(m, "TOL🚀") {
		t.Fatalf("mixed truncation broke prefix: %q", m)
	}
}

func TestReadAllLimited(t *testing.T) {
	// 恰好到上限：允许
	data, err := readAllLimited(strings.NewReader("0123456789"), 10)
	if err != nil || string(data) != "0123456789" {
		t.Fatalf("at limit = %q, %v", data, err)
	}
	// 超过上限 1 字节：报结构化错误
	_, err = readAllLimited(strings.NewReader("0123456789X"), 10)
	if err == nil {
		t.Fatal("oversize input should error")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "cli.input_too_large" {
		t.Fatalf("oversize error = %v, want cli.input_too_large", err)
	}
	// 文件版同样有上限
	path := filepath.Join(t.TempDir(), "big.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 11)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileLimited(path, 10); err == nil {
		t.Fatal("readFileLimited should reject oversize file")
	}
	if got, err := readFileLimited(path, 11); err != nil || string(got) != strings.Repeat("x", 11) {
		t.Fatalf("readFileLimited at limit: len=%d err=%v", len(got), err)
	}
}

func TestDiffLimitedReturnsWarningAndNonZero(t *testing.T) {
	orig := diffLimit
	t.Cleanup(func() { diffLimit = orig })
	// 行数预检直接拒绝：没有保底差异，不能输出只有两行头部的空结果或声称已输出保底。
	diffLimit = diffx.Limit{MaxCells: 1, MaxBytes: 1, MaxLines: 1, Timeout: time.Nanosecond}
	tmp := t.TempDir()
	a := filepath.Join(tmp, "a.txt")
	b := filepath.Join(tmp, "b.txt")
	out := filepath.Join(tmp, "diff.txt")
	if err := os.WriteFile(a, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("one\nTWO\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("keep-existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cmdDiff([]string{"-a", a, "-b", b, "-o", out})
	if err == nil {
		t.Fatal("limited diff should return a non-nil error so the CLI exits non-zero")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "cli.diff_no_result" {
		t.Fatalf("diff error = %v, want cli.diff_no_result", err)
	}
	// 无结果返回失败时不能截断 / 覆盖已有输出文件。
	if data, rerr := os.ReadFile(out); rerr != nil || string(data) != "keep-existing" {
		t.Fatalf("no-result diff touched existing output: data=%q err=%v", data, rerr)
	}
	// 进入比较后超限：应输出保底差异并返回 cli.diff_limited。
	diffLimit = diffx.Limit{MaxCells: 1, MaxBytes: diffx.DefaultLimit().MaxBytes, MaxLines: 100, Timeout: time.Second}
	err = cmdDiff([]string{"-a", a, "-b", b, "-o", out})
	if !errors.As(err, &ie) || ie.Key != "cli.diff_limited" {
		t.Fatalf("fallback diff error = %v, want cli.diff_limited", err)
	}
	if data, rerr := os.ReadFile(out); rerr != nil || len(data) == 0 {
		t.Fatalf("fallback diff output missing: len=%d err=%v", len(data), rerr)
	}
	// 正常预算：不报错。
	diffLimit = diffx.DefaultLimit()
	if err := cmdDiff([]string{"-a", a, "-b", b, "-o", out}); err != nil {
		t.Fatalf("normal diff failed: %v", err)
	}
}

func TestSubcommandHelp(t *testing.T) {
	// --help / -help 不能落进输入读取（否则会报 no_input 或把 --help 当内容）。
	for _, args := range [][]string{
		{"json", "--help"},
		{"diff", "--help"},
		{"hash", "crack", "--help"},
		{"github", "search", "--help"},
		{"qr", "-help"},
	} {
		if code := Run(args, "test"); code != 0 {
			t.Errorf("Run(%v) = %d, want 0 (help)", args, code)
		}
	}
	// -h 在 hash crack 里是哈希目标，不是帮助。
	if wantsHelp([]string{"crack", "-h", "5d41402abc4b2a76b9719d911017c592"}) {
		t.Fatal("wantsHelp must not treat -h as help")
	}
	if got := subcommandUsage("hash", []string{"crack", "--help"}); got != "cli.hash_crack_usage" {
		t.Fatalf("hash crack usage key = %q", got)
	}
	if got := subcommandUsage("github", []string{"search", "--help"}); got != "cli.github_search_usage" {
		t.Fatalf("github search usage key = %q", got)
	}
	if got := subcommandUsage("nope", nil); got != "" {
		t.Fatalf("unknown command usage key = %q", got)
	}
}

// TestCLIFileReadLimits 覆盖所有本地文件输入入口（diff 两个文件、image、
// qr decode、-i）都走 cliInputLimit，超限返回结构化的 cli.input_too_large。
func TestCLIFileReadLimits(t *testing.T) {
	orig := cliInputLimit
	t.Cleanup(func() { cliInputLimit = orig })
	tmp := t.TempDir()
	writeFile := func(name string, data []byte) string {
		t.Helper()
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ten := []byte("0123456789") // > 小测试上限 8 字节
	aBig := writeFile("a-big.txt", ten)
	bBig := writeFile("b-big.txt", ten)
	aSmall := writeFile("a-small.txt", []byte("1234"))
	imgIn := writeFile("in.png", append(append([]byte{}, imgx.Sample()...), 0))
	qrIn := writeFile("qr.bin", []byte("this is not a qr png and is longer than 8 bytes"))
	out := filepath.Join(tmp, "out.txt")

	assertTooLarge := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected cli.input_too_large, got nil", name)
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "cli.input_too_large" {
			t.Fatalf("%s: error = %v, want cli.input_too_large", name, err)
		}
	}

	cliInputLimit = 8
	assertTooLarge("diff first file", cmdDiff([]string{"-a", aBig, "-b", aSmall, "-o", out}))
	// 第二个文件同样受限：a 很小、b 超限时也必须报错。
	assertTooLarge("diff second file", cmdDiff([]string{"-a", aSmall, "-b", bBig, "-o", out}))
	assertTooLarge("image input", cmdImage([]string{"-i", imgIn}))
	assertTooLarge("qr decode input", cmdQR([]string{"decode", qrIn}))
	_, err := readInput(parsed{flags: map[string]string{"i": aBig}, bools: map[string]bool{}}, "")
	assertTooLarge("readInput -i", err)

	// 调回正常上限：同样的文件不再是体积错误。
	cliInputLimit = orig
	if err := cmdDiff([]string{"-a", aSmall, "-b", bBig, "-o", out}); err != nil {
		t.Fatalf("normal-limit diff failed: %v", err)
	}
	if got, err := readInput(parsed{flags: map[string]string{"i": aBig}, bools: map[string]bool{}}, ""); err != nil || got != string(ten) {
		t.Fatalf("normal-limit readInput = %q, %v", got, err)
	}
}

func TestHashCLIPositionalAlgorithm(t *testing.T) {
	tmp := t.TempDir()
	in := filepath.Join(tmp, "input.txt")
	if err := os.WriteFile(in, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"sha256", "-i", in}, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad\n"},
		{[]string{"md5", "-i", in}, "900150983cd24fb0d6963f7d28e17f72\n"},
		{[]string{"-a", "sha256", "-i", in}, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad\n"},
	}
	for _, tc := range cases {
		got, err := captureCLIStdout(t, func() error { return cmdHash(tc.args) })
		if err != nil {
			t.Fatalf("cmdHash(%v): %v", tc.args, err)
		}
		if got != tc.want {
			t.Fatalf("cmdHash(%v) output = %q, want %q", tc.args, got, tc.want)
		}
	}
	// 未指定算法时仍是兼容的全量输出。
	got, err := captureCLIStdout(t, func() error { return cmdHash([]string{"-i", in}) })
	if err != nil || !strings.Contains(got, "MD5: 900150983cd24fb0d6963f7d28e17f72") || !strings.Contains(got, "SHA-256: ba7816bf") {
		t.Fatalf("cmdHash default output = %q, err=%v", got, err)
	}
	// 明确指定未知算法必须报错，不能静默回退成全量输出。
	got, err = captureCLIStdout(t, func() error { return cmdHash([]string{"bogus", "-i", in}) })
	if err == nil || got != "" {
		t.Fatalf("cmdHash bogus = output %q err=%v, want error and no output", got, err)
	}
}

func TestImageDefaultOutputMatchesEncoding(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 20), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("photo.jpg", buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdImage([]string{"photo.jpg", "-w", "4"}); err != nil {
		t.Fatalf("cmdImage default JPEG output: %v", err)
	}
	out, err := os.ReadFile("output.jpg")
	if err != nil {
		t.Fatalf("default JPEG input should write output.jpg: %v", err)
	}
	if len(out) < 2 || out[0] != 0xff || out[1] != 0xd8 {
		t.Fatalf("output.jpg is not JPEG data: % X", out[:min(2, len(out))])
	}
	if _, err := os.Stat("output.png"); !os.IsNotExist(err) {
		t.Fatalf("default JPEG input should not create output.png: %v", err)
	}
	// 显式 -format jpg 同样不能落成 .png。
	if err := os.Remove("output.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := cmdImage([]string{"-i", "photo.jpg", "-format", "jpg"}); err != nil {
		t.Fatalf("cmdImage explicit jpg output: %v", err)
	}
	if got, err := os.ReadFile("output.jpg"); err != nil || len(got) < 2 || got[0] != 0xff || got[1] != 0xd8 {
		t.Fatalf("explicit -format jpg should write output.jpg: len=%d err=%v", len(got), err)
	}
}

func TestGithubConfigValidatesPrefix(t *testing.T) {
	got, err := captureCLIStdout(t, func() error {
		return cmdGithub([]string{"https://github.com/a/b", "-mode", "config", "-prefix", `https://mirror.test/";echo PWNED;"`})
	})
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.ghx.custom_prefix" || got != "" {
		t.Fatalf("unsafe config prefix: output=%q err=%v, want err.ghx.custom_prefix and no output", got, err)
	}
	got, err = captureCLIStdout(t, func() error {
		return cmdGithub([]string{"https://github.com/a/b", "-mode", "config", "-prefix", "  https://mirror.example/base  "})
	})
	if err != nil {
		t.Fatalf("valid config prefix: %v", err)
	}
	want := `git config --global url."https://mirror.example/base/https://github.com/".insteadOf "https://github.com/"`
	if !strings.Contains(got, want) {
		t.Fatalf("normalized config prefix missing from output:\n%s", got)
	}
}

func TestTimeCronRejectsInvalidStart(t *testing.T) {
	got, err := captureCLIStdout(t, func() error {
		return cmdTime([]string{"cron", "*/5 * * * *", "definitely-not-a-time"})
	})
	if err == nil || got != "" {
		t.Fatalf("invalid cron start: output=%q err=%v, want error and no output", got, err)
	}
}
