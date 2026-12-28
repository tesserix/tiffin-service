// Package media stores item photos in an S3-compatible bucket.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var ErrNotFound = errors.New("photo not found")

type Config struct {
	Endpoint, Bucket, Region, AccessKey, SecretKey string
}

type S3 struct {
	client *s3.Client
	bucket string
}

func NewS3(ctx context.Context, c Config) (*S3, error) {
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(c.Region)}
	if c.AccessKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, "")))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &S3{client: client, bucket: c.Bucket}, nil
}

func (s *S3) Put(ctx context.Context, key, contentType string, body io.Reader) error {
	input := &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, Body: body, ContentType: &contentType}
	if strings.HasPrefix(key, "orders/") || strings.HasPrefix(key, "private/") {
		input.IfNoneMatch = aws.String("*")
		input.CacheControl = aws.String("private, no-store")
	}
	_, err := s.client.PutObject(ctx, input)
	var response interface{ HTTPStatusCode() int }
	if input.IfNoneMatch != nil && errors.As(err, &response) && response.HTTPStatusCode() == 412 {
		return nil
	}
	if err != nil {
		return fmt.Errorf("put photo %s: %w", key, err)
	}
	return nil
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, string, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	var nf *types.NoSuchKey
	if errors.As(err, &nf) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("get photo %s: %w", key, err)
	}
	return out.Body, aws.ToString(out.ContentType), nil
}

// EnsureBucket creates the bucket when it is missing, retrying while a local store starts up. Only used with a custom endpoint.
func (s *S3) EnsureBucket(ctx context.Context) error {
	var last error
	for range 15 {
		if _, last = s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket}); last == nil {
			return nil
		}
		if _, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket}); err == nil {
			return nil
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("ensure bucket %s: %w", s.bucket, last)
}

// InvoiceLink presigns a single PDF. The handler must authorize the order first.
func (s *S3) InvoiceLink(ctx context.Context, id string, ttl time.Duration) (string, error) {
	req, err := s3.NewPresignClient(s.client).PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     &s.bucket,
		Key:                        aws.String("orders/" + id + "/invoice.pdf"),
		ResponseContentDisposition: aws.String(`attachment; filename="MD-` + id + `.pdf"`),
		ResponseContentType:        aws.String("application/pdf"),
		ResponseCacheControl:       aws.String("private, no-store"),
	}, func(opts *s3.PresignOptions) { opts.Expires = ttl })
	if err != nil {
		return "", errors.New("unable to sign invoice")
	}
	return req.URL, nil
}
