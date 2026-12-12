package assets

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// S3Config 定义 S3 兼容对象存储（AWS S3、Cloudflare R2、OSS、COS、MinIO 等）的图片上传配置。
type S3Config struct {
	Enabled         bool   `json:"enabled"`
	Endpoint        string `json:"endpoint"`
	Bucket          string `json:"bucket"`
	Region          string `json:"region"`
	AccessKeyID     string `json:"accessKeyID"`
	SecretAccessKey string `json:"-"` // 单独以 0600 权限文件持久化，不写入普通设置文件
	PublicURL       string `json:"publicURL"`
	PathPrefix      string `json:"pathPrefix"`
	ForcePathStyle       bool   `json:"forcePathStyle"`
	DisableFallbackLocal bool   `json:"disableFallbackLocal,omitempty"`
}

var s3HTTPClient = &http.Client{Timeout: 30 * time.Second}

// Validate 检查启用 S3 上传时的必填项与端点格式，错误信息不包含密钥内容。
func (c S3Config) Validate() error {
	ep := strings.TrimSpace(c.Endpoint)
	if ep == "" {
		return errors.New("请填写 S3 Endpoint")
	}
	u, err := url.Parse(ep)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("S3 Endpoint 需为有效的 http(s) 地址")
	}
	if strings.TrimSpace(c.Bucket) == "" {
		return errors.New("请填写 Bucket 名称")
	}
	if strings.TrimSpace(c.AccessKeyID) == "" {
		return errors.New("请填写 Access Key ID")
	}
	if strings.TrimSpace(c.SecretAccessKey) == "" {
		return errors.New("请填写 Secret Access Key")
	}
	if pub := strings.TrimSpace(c.PublicURL); pub != "" {
		pu, perr := url.Parse(pub)
		if perr != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" {
			return errors.New("访问域名（Public URL）需为有效的 http(s) 地址")
		}
	}
	return nil
}

func (c S3Config) effectiveRegion() string {
	if r := strings.TrimSpace(c.Region); r != "" {
		return r
	}
	return "auto"
}

// ImportImageWithS3 在启用 S3 时先上传图片并返回远程 URL；失败时按 FallbackLocal 决定是否回退本地保存。
func ImportImageWithS3(ctx context.Context, documentPath, source string, cfg S3Config) (*ImportResult, error) {
	if !cfg.Enabled {
		return ImportImage(documentPath, source)
	}
	raw, uri, format, err := readSourceImage(source)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(source)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	return uploadOrFallback(ctx, documentPath, stem, ext, format, raw, uri, cfg)
}

// SaveImageBytesWithS3 在启用 S3 时先上传内存图片并返回远程 URL；失败时按 FallbackLocal 决定是否回退本地保存。
func SaveImageBytesWithS3(ctx context.Context, documentPath, stem string, raw []byte, cfg S3Config) (*ImportResult, error) {
	if !cfg.Enabled {
		return SaveImageBytes(documentPath, stem, raw)
	}
	format, err := validateImageBytes(raw, true)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(stem) == "" {
		stem = "image"
	}
	return uploadOrFallback(ctx, documentPath, stem, "", format, raw, encodeDataURI(raw, format), cfg)
}

func uploadOrFallback(ctx context.Context, documentPath, stem, ext, format string, raw []byte, uri string, cfg S3Config) (*ImportResult, error) {
	uploaded, err := uploadValidatedImageS3(ctx, cfg, stem, ext, format, raw, time.Now().UTC())
	if err == nil {
		return &ImportResult{Path: uploaded, DataURI: uri}, nil
	}
	if cfg.DisableFallbackLocal {
		return nil, err
	}
	res, localErr := writeImportedImage(documentPath, stem, ext, format, raw, uri)
	if localErr != nil {
		return nil, fmt.Errorf("S3 上传失败（%v），且回退本地保存失败：%w", err, localErr)
	}
	res.Warning = "S3 上传失败，已保存到本地：" + err.Error()
	return res, nil
}

// TestS3Connection 通过签名 HEAD 请求校验 Endpoint、Bucket 与访问密钥是否可用，不写入测试文件。
func TestS3Connection(ctx context.Context, cfg S3Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	targetURL, host, canonicalURI, err := buildS3RequestURL(cfg, "")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL, nil)
	if err != nil {
		return err
	}
	signS3Request(req, host, canonicalURI, nil, "", cfg, time.Now().UTC())
	resp, err := s3HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 S3 服务：%w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return formatS3StatusError("连接测试失败", resp.StatusCode, "")
}

func uploadValidatedImageS3(ctx context.Context, cfg S3Config, stem, ext, format string, raw []byte, now time.Time) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	contentType := s3ContentType(format)
	key := buildS3ObjectKey(cfg.PathPrefix, stem, ext, format, raw, now)
	targetURL, host, canonicalURI, err := buildS3RequestURL(cfg, key)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(raw))
	req.Header.Set("Content-Type", contentType)
	signS3Request(req, host, canonicalURI, raw, contentType, cfg, now)
	resp, err := s3HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("上传请求失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", formatS3StatusError("上传失败", resp.StatusCode, string(body))
	}
	return buildS3PublicURL(cfg, key, targetURL), nil
}

func formatS3StatusError(prefix string, status int, body string) error {
	switch status {
	case http.StatusForbidden:
		return fmt.Errorf("%s（403 鉴权失败，请检查 Access Key / Secret Key 或 Bucket 权限）", prefix)
	case http.StatusNotFound:
		return fmt.Errorf("%s（404 未找到 Bucket，请检查 Bucket 名称与 Endpoint）", prefix)
	case http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return fmt.Errorf("%s（%d 区域或路径模式不匹配，请检查 Region 或切换 Path-Style）", prefix, status)
	default:
		msg := strings.TrimSpace(body)
		if len(msg) > 120 {
			msg = msg[:120] + "…"
		}
		if msg != "" {
			return fmt.Errorf("%s（HTTP %d：%s）", prefix, status, msg)
		}
		return fmt.Errorf("%s（HTTP %d）", prefix, status)
	}
}

func s3ContentType(format string) string {
	switch format {
	case "png":
		return "image/png"
	case "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

func buildS3ObjectKey(prefix, stem, ext, format string, raw []byte, now time.Time) string {
	actualExt := strings.ToLower(ext)
	if actualExt != "."+format && !(format == "jpeg" && actualExt == ".jpg") {
		ext = map[string]string{"png": ".png", "jpeg": ".jpg", "gif": ".gif", "webp": ".webp", "svg": ".svg"}[format]
	}
	cleanStem := sanitizeS3Segment(stem)
	if cleanStem == "" {
		cleanStem = "image"
	}
	sum := sha256.Sum256(raw)
	filename := fmt.Sprintf("%s-%s%s", cleanStem, hex.EncodeToString(sum[:4]), ext)

	p := strings.TrimSpace(prefix)
	if p != "" {
		p = strings.NewReplacer(
			"{year}", now.Format("2006"),
			"{month}", now.Format("01"),
			"{day}", now.Format("02"),
		).Replace(p)
		p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
	}
	if p == "" {
		return filename
	}
	return path.Clean(p + "/" + filename)
}

func sanitizeS3Segment(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func shouldUsePathStyle(u *url.URL, cfg S3Config) bool {
	if cfg.ForcePathStyle {
		return true
	}
	host := u.Hostname()
	if host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	// Endpoint 已包含路径或本身就是 bucket 子域名路径时走 Path-Style。
	if strings.Trim(u.Path, "/") != "" {
		return true
	}
	return false
}

func buildS3RequestURL(cfg S3Config, key string) (fullURL, host, canonicalURI string, err error) {
	u, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil {
		return "", "", "", err
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	basePath := strings.TrimRight(u.Path, "/")
	var segments []string
	if basePath != "" {
		for _, seg := range strings.Split(strings.TrimPrefix(basePath, "/"), "/") {
			if seg != "" {
				segments = append(segments, seg)
			}
		}
	}
	if shouldUsePathStyle(u, cfg) {
		host = u.Host
		segments = append(segments, bucket)
	} else {
		host = bucket + "." + u.Host
	}
	if key != "" {
		for _, seg := range strings.Split(strings.TrimPrefix(key, "/"), "/") {
			if seg != "" {
				segments = append(segments, seg)
			}
		}
	}
	escaped := make([]string, len(segments))
	for i, seg := range segments {
		escaped[i] = awsPercentEncode(seg)
	}
	canonicalURI = "/" + strings.Join(escaped, "/")
	fullURL = u.Scheme + "://" + host + canonicalURI
	return fullURL, host, canonicalURI, nil
}

func buildS3PublicURL(cfg S3Config, key, fallbackURL string) string {
	pub := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	var out string
	if pub == "" {
		out = fallbackURL
	} else {
		segs := strings.Split(strings.TrimPrefix(key, "/"), "/")
		for i, seg := range segs {
			segs[i] = awsPercentEncode(seg)
		}
		out = pub + "/" + strings.Join(segs, "/")
	}
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(out)
}

func signS3Request(req *http.Request, host, canonicalURI string, payload []byte, contentType string, cfg S3Config, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	payloadSum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(payloadSum[:])

	req.Host = host
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	headers := map[string]string{
		"host":                 strings.ToLower(host),
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if contentType != "" {
		headers["content-type"] = contentType
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonicalHeaders strings.Builder
	for _, k := range keys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(strings.TrimSpace(headers[k]))
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(keys, ";")

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		"", // 无查询参数
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	region := cfg.effectiveRegion()
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+strings.TrimSpace(cfg.SecretAccessKey)), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	auth := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		strings.TrimSpace(cfg.AccessKeyID),
		scope,
		signedHeaders,
		signature,
	)
	req.Header.Set("Authorization", auth)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// awsPercentEncode 按 AWS SigV4 规范对单个路径段做 RFC 3986 编码。
func awsPercentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
