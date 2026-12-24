package updates

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"testing"
	"time"
)

// TestRealOpenViaMirrors 用真实的 GitHub 镜像下载 TOL 已发布版本的更新归档；
// 需要外网访问镜像，默认 Skip，只有显式 TOL_UPDATE_REAL_TEST=1 才运行。
func TestRealOpenViaMirrors(t *testing.T) {
	if os.Getenv("TOL_UPDATE_REAL_TEST") != "1" {
		t.Skip("set TOL_UPDATE_REAL_TEST=1 to exercise real GitHub mirrors")
	}
	const asset = "https://github.com/lishuangquan1987/tol/releases/download/v0.3.1/tol-0.3.1-darwin-arm64.tar.gz"
	s := NewSource(testRepo, testTarget, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	rc, err := s.Open(ctx, asset)
	if err != nil {
		t.Fatalf("Open via real mirrors: %v", err)
	}
	body, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read real archive: %v", err)
	}
	if len(body) < 1<<20 {
		t.Fatalf("real archive too small: %d bytes", len(body))
	}
	// 真实内容还得能解压：首页字节是 gzip 头说明不是门户 HTML / 错误页。
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("real archive is not gzip: %v", err)
	}
	header := make([]byte, 512)
	n, err := io.ReadFull(zr, header)
	_ = zr.Close()
	if err != nil && err != io.ErrUnexpectedEOF {
		t.Fatalf("decompress real archive: %v", err)
	}
	if n < 265 || string(header[:5]) != "tol-0" {
		t.Fatalf("real archive does not look like a TOL tarball: %q", header[:n])
	}
}
