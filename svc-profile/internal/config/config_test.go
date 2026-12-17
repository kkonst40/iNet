package config

import (
	"testing"
)

func TestLoadUsesDefaults(t *testing.T) {
	required := map[string]string{
		"ENV":                      "dev",
		"PORT":                     "8080",
		"GRPC_PORT":                "50051",
		"SSO_URL":                  "sso-app:50051",
		"REQUEST_TIMEOUT":          "5",
		"JWT_SECRET":               "secret",
		"JWT_ISSUER":               "issoapi",
		"JWT_AUDIENCE":             "iclient",
		"DB_HOST":                  "profile-db",
		"DB_PORT":                  "5432",
		"POSTGRES_USER":            "user",
		"POSTGRES_PASSWORD":        "password",
		"POSTGRES_DB":              "db",
		"KAFKA_HOST":               "kafka",
		"KAFKA_PORT":               "29092",
		"IP_RATE_LIMIT":            "5",
		"IP_RATE_MAX_BURST":        "15",
		"IP_RATE_CLEANUP_INTERVAL": "60",
		"IP_RATE_IDLE_LIFETIME":    "180",
		"S3_ENDPOINT":              "profile-minio:9000",
		"S3_ACCESS_KEY":            "key",
		"S3_SECRET_KEY":            "secret",
		"S3_BUCKET":                "profile-media",
	}

	for key, value := range required {
		t.Setenv(key, value)
	}

	for _, key := range []string{
		"MAX_REQUEST_BODY_BYTES",
		"NICKNAME_MAX_LENGTH",
		"BIO_MAX_LENGTH",
		"PHOTO_MAX_BYTES",
		"AVATAR_SIZE_PX",
		"AVATAR_JPEG_QUALITY",
		"AVATAR_MAX_SOURCE_PIXELS",
		"AVATAR_MAX_SOURCE_DIMENSION",
		"S3_REGION",
		"S3_USE_SSL",
		"S3_PUBLIC_BASE_URL",
	} {
		t.Setenv(key, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.MaxRequestBodyBytes != DefaultMaxRequestBodyBytes {
		t.Fatalf("MaxRequestBodyBytes = %d, want %d", cfg.MaxRequestBodyBytes, DefaultMaxRequestBodyBytes)
	}
	if cfg.Limits.PhotoMaxBytes != DefaultPhotoMaxBytes {
		t.Fatalf("PhotoMaxBytes = %d, want %d", cfg.Limits.PhotoMaxBytes, DefaultPhotoMaxBytes)
	}
	if cfg.Limits.NicknameMaxLength != defaultNicknameMaxLength {
		t.Fatalf("NicknameMaxLength = %d, want %d", cfg.Limits.NicknameMaxLength, defaultNicknameMaxLength)
	}
	if cfg.Limits.BioMaxLength != defaultBioMaxLength {
		t.Fatalf("BioMaxLength = %d, want %d", cfg.Limits.BioMaxLength, defaultBioMaxLength)
	}
	if cfg.Avatar.Size != DefaultAvatarSize {
		t.Fatalf("Avatar.Size = %d, want %d", cfg.Avatar.Size, DefaultAvatarSize)
	}
	if cfg.Avatar.JPEGQuality != DefaultAvatarJPEGQuality {
		t.Fatalf("Avatar.JPEGQuality = %d, want %d", cfg.Avatar.JPEGQuality, DefaultAvatarJPEGQuality)
	}
	if cfg.Avatar.MaxSourcePixels != DefaultAvatarMaxSourcePixels {
		t.Fatalf("Avatar.MaxSourcePixels = %d, want %d", cfg.Avatar.MaxSourcePixels, DefaultAvatarMaxSourcePixels)
	}
	if cfg.Avatar.MaxSourceDimension != DefaultAvatarMaxSourceDimension {
		t.Fatalf("Avatar.MaxSourceDimension = %d, want %d", cfg.Avatar.MaxSourceDimension, DefaultAvatarMaxSourceDimension)
	}
	if cfg.S3.Region != "us-east-1" {
		t.Fatalf("S3.Region = %q, want us-east-1", cfg.S3.Region)
	}
	if cfg.S3.PublicBaseURL != "/media" {
		t.Fatalf("S3.PublicBaseURL = %q, want /media", cfg.S3.PublicBaseURL)
	}
}
