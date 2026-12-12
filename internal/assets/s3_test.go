package assets

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 120, G: 180, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestS3UploadAndConnection(t *testing.T) {
	rawPNG := makeTinyPNG(t)
	var gotMethod, gotPath, gotAuth, gotContentType, gotSha string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		gotSha = r.Header.Get("x-amz-content-sha256")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := S3Config{
		Enabled:         true,
		Endpoint:        srv.URL,
		Bucket:          "notes-bucket",
		Region:          "auto",
		AccessKeyID:     "AKIAEXAMPLE",
		SecretAccessKey: "super-secret-value-never-leak",
		PublicURL:       "https://img.example.com",
		PathPrefix:           "lmd/{year}/{month}",
		ForcePathStyle:       true,
		DisableFallbackLocal: true,
	}

	// 1. 测试 HEAD 连接校验。
	if err := TestS3Connection(context.Background(), cfg); err != nil {
		t.Fatalf("TestS3Connection: %v", err)
	}
	if gotMethod != http.MethodHead || gotPath != "/notes-bucket" {
		t.Fatalf("HEAD 请求异常: method=%s path=%s", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") {
		t.Fatalf("Authorization 头格式异常: %q", gotAuth)
	}

	// 2. 测试图片字节上传并返回 PublicURL。
	res, err := SaveImageBytesWithS3(context.Background(), "", "photo", rawPNG, cfg)
	if err != nil {
		t.Fatalf("SaveImageBytesWithS3: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("预期 PUT，实际 %s", gotMethod)
	}
	if gotContentType != "image/png" {
		t.Fatalf("预期 image/png，实际 %q", gotContentType)
	}
	if gotSha == "" || !bytes.Equal(gotBody, rawPNG) {
		t.Fatalf("上传体或哈希不匹配: sha=%q bodyLen=%d", gotSha, len(gotBody))
	}
	if !strings.HasPrefix(res.Path, "https://img.example.com/lmd/") || !strings.HasSuffix(res.Path, ".png") {
		t.Fatalf("返回 PublicURL 异常: %q", res.Path)
	}
	if res.Warning != "" {
		t.Fatalf("成功上传不应有 Warning: %q", res.Warning)
	}
}

func TestS3FallbackLocalAndNoSecretLeak(t *testing.T) {
	rawPNG := makeTinyPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	docDir := t.TempDir()
	docPath := filepath.Join(docDir, "demo.md")
	if err := os.WriteFile(docPath, []byte("# demo\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	srcImg := filepath.Join(docDir, "shot.png")
	if err := os.WriteFile(srcImg, rawPNG, 0o644); err != nil {
		t.Fatalf("WriteFile shot.png: %v", err)
	}

	secret := "TOP_SECRET_KEY_123456"
	cfg := S3Config{
		Enabled:         true,
		Endpoint:        srv.URL,
		Bucket:          "notes-bucket",
		AccessKeyID:     "AKIAEXAMPLE",
		SecretAccessKey:      secret,
		ForcePathStyle:       true,
		DisableFallbackLocal: true,
	}

	// 不回退时返回错误且不泄露 Secret。
	if _, err := ImportImageWithS3(context.Background(), docPath, srcImg, cfg); err == nil {
		t.Fatal("403 时应返回错误")
	} else if strings.Contains(err.Error(), secret) {
		t.Fatalf("错误信息泄露了 Secret: %v", err)
	}

	// 开启回退时应保存到本地 assets 并带 Warning。
	cfg.DisableFallbackLocal = false
	res, err := ImportImageWithS3(context.Background(), docPath, srcImg, cfg)
	if err != nil {
		t.Fatalf("开启回退后不应报错: %v", err)
	}
	if !strings.HasPrefix(res.Path, "./assets/demo/shot") || res.Warning == "" {
		t.Fatalf("回退结果异常: %+v", res)
	}
	if strings.Contains(res.Warning, secret) {
		t.Fatalf("Warning 泄露了 Secret: %q", res.Warning)
	}
}
