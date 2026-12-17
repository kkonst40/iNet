package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kkonst40/svc-profile/internal/config"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// PhotoStorage stores profile photos. The interface keeps the profile service
// independent from a concrete object-storage implementation.
type PhotoStorage interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	PublicURL(key string) string
}

type S3 struct {
	client        *minio.Client
	bucket        string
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
		bucket:        cfg.S3.Bucket,
		publicBaseURL: cfg.S3.PublicBaseURL,
	}, nil
}

// EnsureBucket creates the photo bucket if it does not exist yet and makes
// objects publicly readable. Photos are served by nginx under /media/, so
// anonymous GET access is intentional; writes still require the service
// credentials.
func (s *S3) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check bucket %q: %w", s.bucket, err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket %q: %w", s.bucket, err)
		}
	}

	policy := fmt.Sprintf(
		`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`,
		s.bucket,
	)
	if err := s.client.SetBucketPolicy(ctx, s.bucket, policy); err != nil {
		return fmt.Errorf("set public read policy on bucket %q: %w", s.bucket, err)
	}

	return nil
}

func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) (err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("put", err, time.Since(start))
	}()

	_, err = s.client.PutObject(
		ctx,
		s.bucket,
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

func (s *S3) Delete(ctx context.Context, key string) (err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("delete", err, time.Since(start))
	}()

	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object %q: %w", key, err)
	}

	return nil
}

func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	object, err := s.Read(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = object.Close()
	}()

	data, err := io.ReadAll(object)
	if err != nil {
		return nil, fmt.Errorf("read object %q: %w", key, err)
	}

	return data, nil
}

func (s *S3) PublicURL(key string) string {
	if key == "" {
		return ""
	}

	return strings.TrimRight(s.publicBaseURL, "/") + "/" + strings.TrimLeft(key, "/")
}

// Read is a small helper used by tests and future streaming endpoints.
func (s *S3) Read(ctx context.Context, key string) (object io.ReadCloser, err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveS3Operation("open", err, time.Since(start))
	}()

	object, err = s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}

	return object, nil
}
