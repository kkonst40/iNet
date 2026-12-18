package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultRequestTimeoutSeconds        = 30
	DefaultMaxRequestBodyBytes    int64 = 1 << 20
	DefaultMaxUploadBytes         int64 = 10 << 20
	DefaultMaxSourcePixels        int64 = 25_000_000
	DefaultMaxSourceDimension           = 8192
	DefaultPostFullDimension            = 2048
	DefaultPostThumbDimension           = 640
	DefaultChatFullDimension            = 1600
	DefaultChatThumbDimension           = 320
	DefaultJPEGQuality                  = 85
	DefaultPendingTTLHours              = 24
	DefaultCleanupIntervalMinutes       = 60
	DefaultMaxConcurrentJobs            = 4
	DefaultMetricsPort                  = "9090"
)

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

type JWTConfig struct {
	SecretKey string
	Issuer    string
	Audience  string
}

// S3Config describes the MinIO/S3 instance and the two buckets owned by the
// media service. PublicBaseURL is the nginx location used for public assets.
type S3Config struct {
	Endpoint      string
	AccessKey     string
	SecretKey     string
	PublicBucket  string
	PrivateBucket string
	Region        string
	UseSSL        bool
	PublicBaseURL string
}

type LimitsConfig struct {
	MaxUploadBytes     int64
	MaxSourcePixels    int64
	MaxSourceDimension int
	PostFullDimension  int
	PostThumbDimension int
	ChatFullDimension  int
	ChatThumbDimension int
	JPEGQuality        int
	PendingTTL         time.Duration
	CleanupInterval    time.Duration
	MaxConcurrentJobs  int
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
}

type RateLimitRuleConfig struct {
	RPS   int
	Burst int
}

type RateLimiterConfig struct {
	Write          RateLimitRuleConfig
	Heavy          RateLimitRuleConfig
	RedisKeyPrefix string
}

type Config struct {
	Env                   string
	LogLevel              string
	Port                  string
	MetricsPort           string
	RequestTimeoutSeconds int
	MaxRequestBodyBytes   int64
	InternalToken         string
	JWT                   JWTConfig
	DB                    DBConfig
	Redis                 RedisConfig
	S3                    S3Config
	Limits                LimitsConfig
	RateLimiter           RateLimiterConfig
}

func Load() (*Config, error) {
	var errs []string

	requiredString := func(key string) string {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			errs = append(errs, key)
			return ""
		}
		return value
	}

	optionalInt := func(key string, defaultValue int) int {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			return defaultValue
		}

		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s must be an integer", key))
			return defaultValue
		}
		return parsed
	}

	optionalInt64 := func(key string, defaultValue int64) int64 {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			return defaultValue
		}

		parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s must be an integer", key))
			return defaultValue
		}
		return parsed
	}

	optionalBool := func(key string, defaultValue bool) bool {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			return defaultValue
		}

		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s must be a boolean", key))
			return defaultValue
		}
		return parsed
	}

	optionalString := func(key, defaultValue string) string {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			return defaultValue
		}
		return strings.TrimSpace(value)
	}

	cfg := &Config{
		Env:                   requiredString("ENV"),
		LogLevel:              os.Getenv("LOG_LEVEL"),
		Port:                  requiredString("PORT"),
		MetricsPort:           optionalString("METRICS_PORT", DefaultMetricsPort),
		RequestTimeoutSeconds: optionalInt("REQUEST_TIMEOUT", DefaultRequestTimeoutSeconds),
		MaxRequestBodyBytes:   optionalInt64("MAX_REQUEST_BODY_BYTES", DefaultMaxRequestBodyBytes),
		InternalToken:         requiredString("MEDIA_INTERNAL_TOKEN"),
		JWT: JWTConfig{
			SecretKey: requiredString("JWT_SECRET"),
			Issuer:    requiredString("JWT_ISSUER"),
			Audience:  requiredString("JWT_AUDIENCE"),
		},
		DB: DBConfig{
			Host:     requiredString("DB_HOST"),
			Port:     requiredString("DB_PORT"),
			User:     requiredString("POSTGRES_USER"),
			Password: requiredString("POSTGRES_PASSWORD"),
			DBName:   requiredString("POSTGRES_DB"),
		},
		Redis: RedisConfig{
			Host:     optionalString("REDIS_HOST", "media-redis"),
			Port:     optionalString("REDIS_PORT", "6379"),
			Password: optionalString("REDIS_PASSWORD", ""),
			DB:       optionalInt("REDIS_DB", 0),
		},
		S3: S3Config{
			Endpoint:      requiredString("S3_ENDPOINT"),
			AccessKey:     requiredString("S3_ACCESS_KEY"),
			SecretKey:     requiredString("S3_SECRET_KEY"),
			PublicBucket:  requiredString("S3_PUBLIC_BUCKET"),
			PrivateBucket: requiredString("S3_PRIVATE_BUCKET"),
			Region:        requiredString("S3_REGION"),
			UseSSL:        optionalBool("S3_USE_SSL", false),
			PublicBaseURL: requiredString("S3_PUBLIC_BASE_URL"),
		},
		Limits: LimitsConfig{
			MaxUploadBytes:     optionalInt64("MEDIA_MAX_UPLOAD_BYTES", DefaultMaxUploadBytes),
			MaxSourcePixels:    optionalInt64("MEDIA_MAX_SOURCE_PIXELS", DefaultMaxSourcePixels),
			MaxSourceDimension: optionalInt("MEDIA_MAX_SOURCE_DIMENSION", DefaultMaxSourceDimension),
			PostFullDimension:  optionalInt("MEDIA_POST_FULL_DIMENSION", DefaultPostFullDimension),
			PostThumbDimension: optionalInt("MEDIA_POST_THUMB_DIMENSION", DefaultPostThumbDimension),
			ChatFullDimension:  optionalInt("MEDIA_CHAT_FULL_DIMENSION", DefaultChatFullDimension),
			ChatThumbDimension: optionalInt("MEDIA_CHAT_THUMB_DIMENSION", DefaultChatThumbDimension),
			JPEGQuality:        optionalInt("MEDIA_JPEG_QUALITY", DefaultJPEGQuality),
			PendingTTL:         time.Duration(optionalInt("MEDIA_PENDING_TTL_HOURS", DefaultPendingTTLHours)) * time.Hour,
			CleanupInterval:    time.Duration(optionalInt("MEDIA_CLEANUP_INTERVAL_MINUTES", DefaultCleanupIntervalMinutes)) * time.Minute,
			MaxConcurrentJobs:  optionalInt("MEDIA_MAX_CONCURRENT_JOBS", DefaultMaxConcurrentJobs),
		},
		RateLimiter: RateLimiterConfig{
			Write: RateLimitRuleConfig{
				RPS:   optionalInt("RATE_LIMIT_WRITE_RPS", 2),
				Burst: optionalInt("RATE_LIMIT_WRITE_BURST", 10),
			},
			Heavy: RateLimitRuleConfig{
				RPS:   optionalInt("RATE_LIMIT_HEAVY_RPS", 1),
				Burst: optionalInt("RATE_LIMIT_HEAVY_BURST", 12),
			},
			RedisKeyPrefix: optionalString("RATE_LIMIT_REDIS_KEY_PREFIX", "ratelimit:svc-media:"),
		},
	}

	validatePositive := func(name string, value int64) {
		if value <= 0 {
			errs = append(errs, name+" must be greater than zero")
		}
	}

	validatePositive("REQUEST_TIMEOUT", int64(cfg.RequestTimeoutSeconds))
	validatePositive("MAX_REQUEST_BODY_BYTES", cfg.MaxRequestBodyBytes)
	validatePositive("MEDIA_MAX_UPLOAD_BYTES", cfg.Limits.MaxUploadBytes)
	validatePositive("MEDIA_MAX_SOURCE_PIXELS", cfg.Limits.MaxSourcePixels)
	validatePositive("MEDIA_MAX_SOURCE_DIMENSION", int64(cfg.Limits.MaxSourceDimension))
	validatePositive("MEDIA_POST_FULL_DIMENSION", int64(cfg.Limits.PostFullDimension))
	validatePositive("MEDIA_POST_THUMB_DIMENSION", int64(cfg.Limits.PostThumbDimension))
	validatePositive("MEDIA_CHAT_FULL_DIMENSION", int64(cfg.Limits.ChatFullDimension))
	validatePositive("MEDIA_CHAT_THUMB_DIMENSION", int64(cfg.Limits.ChatThumbDimension))
	validatePositive("MEDIA_JPEG_QUALITY", int64(cfg.Limits.JPEGQuality))
	validatePositive("MEDIA_PENDING_TTL_HOURS", int64(cfg.Limits.PendingTTL/time.Hour))
	validatePositive("MEDIA_CLEANUP_INTERVAL_MINUTES", int64(cfg.Limits.CleanupInterval/time.Minute))
	validatePositive("MEDIA_MAX_CONCURRENT_JOBS", int64(cfg.Limits.MaxConcurrentJobs))
	validatePositive("RATE_LIMIT_WRITE_RPS", int64(cfg.RateLimiter.Write.RPS))
	validatePositive("RATE_LIMIT_WRITE_BURST", int64(cfg.RateLimiter.Write.Burst))
	validatePositive("RATE_LIMIT_HEAVY_RPS", int64(cfg.RateLimiter.Heavy.RPS))
	validatePositive("RATE_LIMIT_HEAVY_BURST", int64(cfg.RateLimiter.Heavy.Burst))
	if cfg.RateLimiter.RedisKeyPrefix == "" {
		errs = append(errs, "RATE_LIMIT_REDIS_KEY_PREFIX must not be empty")
	}
	if cfg.Redis.Host == "" || cfg.Redis.Port == "" {
		errs = append(errs, "REDIS_HOST and REDIS_PORT must not be empty")
	}
	if cfg.Redis.DB < 0 {
		errs = append(errs, "REDIS_DB must not be negative")
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid or missing environment variables: %s", strings.Join(errs, ", "))
	}

	return cfg, nil
}
