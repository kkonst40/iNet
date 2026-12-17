package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kkonst40/svc-media/internal/config"
	"github.com/kkonst40/svc-media/internal/observability/metrics"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Storage interface {
	Put(ctx context.Context, bucket, key string, data []byte, contentType string) error
	Delete(ctx context.Context, bucket, key string) error
	Open(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	PublicURL(key string) string
	PublicBucket() string
	PrivateBucket() string
	EnsureBuckets(ctx context.Context) error
}

type S3 struct {
	client        *minio.Client
	publicBucket  string
	privateBucket string
	publicBaseURL string
}

func NewS3(cfg *config.Config) (*S3, error) {
	client, err := minio.New(cfg.S3.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.S3.AccessKey, cfg.S3.SecretKey, ""),
		Secure: cfg.S3.UseSSL,
		Region: cfg.S3.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: %w", err)
	}

	return &S3{
		client:        client,
		publicBucket:  cfg.S3.PublicBucket,
		privateBucket: cfg.S3.PrivateBucket,
		publicBaseURL: cfg.S3.PublicBaseURL,
	}, nil
}

// EnsureBuckets creates both media buckets. Only the public bucket gets an
// anonymous read policy; private chat media is served through the API.
func (s *S3) EnsureBuckets(ctx context.Context) error {
	if err := s.ensureBucket(ctx, s.publicBucket, true); err != nil {
		return err
	}
	if err := s.ensureBucket(ctx, s.privateBucket, false); err != nil {
		return err
	}

	return nil
}

func (s *S3) ensureBucket(ctx context.Context, bucket string, publicRead bool) error {
	exists, err := s.client.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("check bucket %q: %w", bucket, err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket %q: %w", bucket, err)
		}
	}

	if !publicRead {
		return nil
	}

	policy := fmt.Sprintf(
		`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`,
		bucket,
	)
	if err := s.client.SetBucketPolicy(ctx, bucket, policy); err != nil {
		return fmt.Errorf("set public read policy on bucket %q: %w", bucket, err)
	}

	return nil
}

func (s *S3) Put(
	ctx context.Context,
	bucket string,
	key string,
	data []byte,
	contentType string,
) (err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("put", err, time.Since(start))
	}()

	_, err = s.client.PutObject(
		ctx,
		bucket,
		key,
		bytes.NewReader(data),
		int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType},
	)
	if err != nil {
		return fmt.Errorf("put object %q: %w", key, err)
	}

	return nil
}

func (s *S3) Delete(ctx context.Context, bucket string, key string) (err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("delete", err, time.Since(start))
	}()

	if err := s.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object %q: %w", key, err)
	}

	return nil
}

func (s *S3) Open(ctx context.Context, bucket string, key string) (object io.ReadCloser, err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("open", err, time.Since(start))
	}()

	object, err = s.client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}

	return object, nil
}

func (s *S3) PublicURL(key string) string {
	if key == "" {
		return ""
	}

	return strings.TrimRight(s.publicBaseURL, "/") + "/" + strings.TrimLeft(key, "/")
}

func (s *S3) PublicBucket() string {
	return s.publicBucket
}

func (s *S3) PrivateBucket() string {
	return s.privateBucket
}
