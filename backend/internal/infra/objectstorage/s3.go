//go:build !nos3

package objectstorage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	platformtracing "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/observability/tracing"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/buildinfo"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type S3Store struct {
	client        *s3.Client
	presignClient *s3.PresignClient
	bucket        string
	prefix        string
}

// storageHTTPClient 为对象存储请求注入固定 User-Agent。
func storageHTTPClient() *http.Client {
	return &http.Client{
		Transport: userAgentTransport{
			base:      http.DefaultTransport,
			userAgent: "DEEIX-Chat/" + buildinfo.ResolveVersion(),
		},
	}
}

type userAgentTransport struct {
	base      http.RoundTripper
	userAgent string
}

func (t userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("User-Agent", t.userAgent)
	return t.base.RoundTrip(cloned)
}

func newS3(ctx context.Context, cfg S3Config) (Store, error) {
	return NewS3(ctx, cfg)
}

func NewS3(ctx context.Context, cfg S3Config) (*S3Store, error) {
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("s3 bucket is required")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "auto"
	}
	options := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
		// 默认 UA 是 Go-http-client/2.0，部分 CDN/网关按 UA 做风控，
		// 表现为请求挂起直到中间层超时（如 524）。统一声明产品标识。
		awsconfig.WithHTTPClient(storageHTTPClient()),
	}
	if strings.TrimSpace(cfg.AccessKeyID) != "" || strings.TrimSpace(cfg.SecretAccessKey) != "" {
		options = append(options, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			strings.TrimSpace(cfg.AccessKeyID),
			strings.TrimSpace(cfg.SecretAccessKey),
			"",
		)))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = cfg.ForcePathStyle
		// 兼容 S3 兼容服务与前置边缘：SDK 默认会给上传附加 CRC32 校验并改用
		// aws-chunked 分块传输，部分网关/加速层无法处理分块体而直接挂起（表现为 524/超时）。
		// 仅在协议要求时计算校验和，保持普通请求体上传。
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	// 直链签发使用独立的客户端：对外地址可与内部读写地址不同（例如内网 endpoint + 公网加速域名）。
	// 预签名结果把 host 一并纳入签名，因此这里必须用客户端实际访问的地址签名。
	presignClient := s3.NewPresignClient(client)
	if publicBaseURL := strings.TrimSpace(cfg.PublicBaseURL); publicBaseURL != "" && publicBaseURL != endpoint {
		publicClient := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(publicBaseURL)
			o.UsePathStyle = cfg.ForcePathStyle
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		})
		presignClient = s3.NewPresignClient(publicClient)
	}
	return &S3Store{
		client:        client,
		presignClient: presignClient,
		bucket:        bucket,
		prefix:        normalizeKey(cfg.Prefix),
	}, nil
}

func (s *S3Store) Put(ctx context.Context, key string, body io.Reader, opts PutOptions) (ObjectInfo, error) {
	normalizedKey := normalizeKey(key)
	if normalizedKey == "" {
		return ObjectInfo{}, ErrInvalidKey
	}
	objectKey := s.objectKey(normalizedKey)
	input := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
		Body:   body,
	}
	if opts.SizeBytes >= 0 {
		input.ContentLength = aws.Int64(opts.SizeBytes)
	}
	if contentType := strings.TrimSpace(opts.ContentType); contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	ctx, span := s.startSpan(ctx, "objectstore.s3.put",
		attribute.Int64("objectstore.size_bytes", opts.SizeBytes),
		attribute.String("objectstore.content_type", strings.TrimSpace(opts.ContentType)),
	)
	_, err := s.client.PutObject(ctx, input)
	platformtracing.RecordError(span, err)
	span.End()
	if err != nil {
		return ObjectInfo{}, err
	}
	return ObjectInfo{Key: normalizedKey, SizeBytes: opts.SizeBytes, ContentType: strings.TrimSpace(opts.ContentType), ModTime: time.Now()}, nil
}

func (s *S3Store) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	normalizedKey := normalizeKey(key)
	if normalizedKey == "" {
		return nil, ObjectInfo{}, ErrInvalidKey
	}
	objectKey := s.objectKey(normalizedKey)
	ctx, span := s.startSpan(ctx, "objectstore.s3.open")
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		platformtracing.RecordError(span, err)
		span.End()
		if isS3NotFound(err) {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, err
	}
	info := ObjectInfo{Key: normalizedKey}
	if output.ContentLength != nil {
		info.SizeBytes = *output.ContentLength
	}
	if output.ContentType != nil {
		info.ContentType = *output.ContentType
	}
	if output.LastModified != nil {
		info.ModTime = *output.LastModified
	}
	span.SetAttributes(attribute.Int64("objectstore.size_bytes", info.SizeBytes))
	return &tracedReadCloser{ReadCloser: output.Body, span: span}, info, nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	normalizedKey := normalizeKey(key)
	if normalizedKey == "" {
		return nil
	}
	objectKey := s.objectKey(normalizedKey)
	ctx, span := s.startSpan(ctx, "objectstore.s3.delete")
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
	})
	platformtracing.RecordError(span, err)
	span.End()
	return err
}

func (s *S3Store) startSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	baseAttrs := []attribute.KeyValue{
		attribute.String("objectstore.system", "s3"),
		attribute.String("objectstore.bucket", s.bucket),
	}
	baseAttrs = append(baseAttrs, attrs...)
	return platformtracing.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(baseAttrs...))
}

type tracedReadCloser struct {
	io.ReadCloser
	span     trace.Span
	once     sync.Once
	closeErr error
}

func (r *tracedReadCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		platformtracing.RecordError(r.span, err)
	}
	return n, err
}

func (r *tracedReadCloser) Close() error {
	r.once.Do(func() {
		r.closeErr = r.ReadCloser.Close()
		if r.closeErr != nil {
			platformtracing.RecordError(r.span, r.closeErr)
		}
		r.span.End()
	})
	return r.closeErr
}

func (s *S3Store) objectKey(key string) string {
	normalizedKey := normalizeKey(key)
	if s == nil || s.prefix == "" {
		return normalizedKey
	}
	return s.prefix + "/" + normalizedKey
}

// PresignGet 签发对象的限时读取地址。签名绑定方法、对象键、过期时间与请求 host，
// 因此对外地址必须与 presignClient 使用的 endpoint 一致。
func (s *S3Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	normalizedKey := normalizeKey(key)
	if normalizedKey == "" {
		return "", ErrInvalidKey
	}
	if ttl <= 0 {
		return "", ErrInvalidKey
	}
	ctx, span := s.startSpan(ctx, "objectstore.s3.presign_get",
		attribute.Int64("objectstore.presign_ttl_seconds", int64(ttl.Seconds())),
	)
	defer span.End()
	request, err := s.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s.objectKey(normalizedKey)),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		platformtracing.RecordError(span, err)
		return "", err
	}
	return request.URL, nil
}

// StatPrimary 只检查当前后端是否存在该对象，用于判断能否签发直链：
// 对象在回退后端（切换前的旧存储）时不能签发，否则浏览器会拿到 404 的直链。
func (s *S3Store) StatPrimary(ctx context.Context, key string) (ObjectInfo, error) {
	normalizedKey := normalizeKey(key)
	if normalizedKey == "" {
		return ObjectInfo{}, ErrInvalidKey
	}
	ctx, span := s.startSpan(ctx, "objectstore.s3.stat")
	defer span.End()
	output, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s.objectKey(normalizedKey)),
	})
	if err != nil {
		platformtracing.RecordError(span, err)
		if isS3NotFound(err) {
			return ObjectInfo{}, ErrNotFound
		}
		return ObjectInfo{}, err
	}
	info := ObjectInfo{Key: normalizedKey}
	if output.ContentLength != nil {
		info.SizeBytes = *output.ContentLength
	}
	if output.ContentType != nil {
		info.ContentType = *output.ContentType
	}
	if output.LastModified != nil {
		info.ModTime = *output.LastModified
	}
	return info, nil
}

func (s *S3Store) Materialize(ctx context.Context, key string) (string, func(), error) {
	reader, _, err := s.Open(ctx, key)
	if err != nil {
		return "", nil, err
	}
	defer reader.Close() //nolint:errcheck
	file, err := os.CreateTemp("", "deeix-chat-object-*")
	if err != nil {
		return "", nil, err
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err = io.Copy(file, reader); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, err
	}
	if err = file.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func isS3NotFound(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		return code == "NoSuchKey" || code == "NotFound" || code == "404"
	}
	return false
}
