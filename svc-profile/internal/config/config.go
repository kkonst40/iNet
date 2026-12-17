package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	// DefaultMaxRequestBodyBytes is the default maximum size of a JSON
	// request body.
	DefaultMaxRequestBodyBytes int64 = 1 << 20

	// DefaultPhotoMaxBytes is the default maximum size of an uploaded photo.
	DefaultPhotoMaxBytes int64 = 5 << 20

	// DefaultAvatarSize is the generated avatar edge length in pixels.
	DefaultAvatarSize = 256

	// DefaultAvatarJPEGQuality is the JPEG quality used for opaque avatars.
	DefaultAvatarJPEGQuality = 85

	// DefaultAvatarMaxSourcePixels limits decompression bombs.
	DefaultAvatarMaxSourcePixels int64 = 25_000_000

	// DefaultAvatarMaxSourceDimension limits the width or height of a source
	// image before it is fully decoded.
	DefaultAvatarMaxSourceDimension = 8192

	// DefaultMetricsPort is the port serving Prometheus metrics.
	DefaultMetricsPort = "9090"

	defaultNicknameMaxLength = 64
	defaultBioMaxLength      = 500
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

type KafkaConfig struct {
	Host string
	Port string
}

type RateLimiterConfig struct {
	Limit                  int
	MaxBurst               int
	CleanupIntervalSeconds int
	IPIdleLifetimeSeconds  int
}

// S3Config describes the MinIO/S3 bucket that stores profile photos.
// Endpoint is the internal address used by the service; PublicBaseURL is the
// nginx location under which objects are exposed to clients.
type S3Config struct {
	Endpoint      string
	AccessKey     string
	SecretKey     string
	Bucket        string
	Region        string
	UseSSL        bool
	PublicBaseURL string
}

type LimitsConfig struct {
	NicknameMaxLength int
	BioMaxLength      int
	PhotoMaxBytes     int64
}

type AvatarConfig struct {
	Size               int
	JPEGQuality        int
	MaxSourcePixels    int64
	MaxSourceDimension int
}

type Config struct {
	Env                   string
	LogLevel              string
	Port                  string
	GRPCPort              string
	MetricsPort           string
	SSOAddress            string
	RequestTimeoutSeconds int
	MaxRequestBodyBytes   int64
	JWT                   JWTConfig
	DB                    DBConfig
	Kafka                 KafkaConfig
	RateLimiter           RateLimiterConfig
	S3                    S3Config
	Limits                LimitsConfig
	Avatar                AvatarConfig
}

func Load() (*Config, error) {
	var (
		errMissing error
		errInvalid error
	)

	addMissing := func(key string) {
		if errMissing == nil {
			errMissing = fmt.Errorf("missing environment variables: %s", key)
		} else {
			errMissing = fmt.Errorf("%w, %s", errMissing, key)
		}
	}

	addInvalid := func(format string, args ...any) {
		err := fmt.Errorf(format, args...)
		if errInvalid == nil {
			errInvalid = err
		} else {
			errInvalid = fmt.Errorf("%w; %w", errInvalid, err)
		}
	}

	getEnvString := func(key string) string {
		val, ok := os.LookupEnv(key)
		if !ok {
			addMissing(key)
			return ""
		}
		return val
	}

	getOptionalString := func(key, defaultValue string) string {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}
		return val
	}

	getEnvInt := func(key string) int {
		val, ok := os.LookupEnv(key)
		if !ok {
			addMissing(key)
			return 0
		}

		valInt, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			addInvalid("environment variable %s must be an integer: %q", key, val)
			return 0
		}

		return valInt
	}

	getOptionalInt64 := func(key string, defaultValue int64) int64 {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}

		valInt, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			addInvalid("environment variable %s must be an integer: %q", key, val)
			return defaultValue
		}

		return valInt
	}

	getOptionalInt := func(key string, defaultValue int) int {
		return int(getOptionalInt64(key, int64(defaultValue)))
	}

	getOptionalBool := func(key string, defaultValue bool) bool {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}

		valBool, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			addInvalid("environment variable %s must be a boolean: %q", key, val)
			return defaultValue
		}

		return valBool
	}

	cfg := &Config{
		Env:                   getEnvString("ENV"),
		LogLevel:              os.Getenv("LOG_LEVEL"),
		Port:                  getEnvString("PORT"),
		GRPCPort:              getEnvString("GRPC_PORT"),
		MetricsPort:           getOptionalString("METRICS_PORT", DefaultMetricsPort),
		SSOAddress:            getEnvString("SSO_URL"),
		RequestTimeoutSeconds: getEnvInt("REQUEST_TIMEOUT"),
		MaxRequestBodyBytes:   getOptionalInt64("MAX_REQUEST_BODY_BYTES", DefaultMaxRequestBodyBytes),
		JWT: JWTConfig{
			SecretKey: getEnvString("JWT_SECRET"),
			Issuer:    getEnvString("JWT_ISSUER"),
			Audience:  getEnvString("JWT_AUDIENCE"),
		},
		DB: DBConfig{
			Host:     getEnvString("DB_HOST"),
			Port:     getEnvString("DB_PORT"),
			User:     getEnvString("POSTGRES_USER"),
			Password: getEnvString("POSTGRES_PASSWORD"),
			DBName:   getEnvString("POSTGRES_DB"),
		},
		Kafka: KafkaConfig{
			Host: getEnvString("KAFKA_HOST"),
			Port: getEnvString("KAFKA_PORT"),
		},
		RateLimiter: RateLimiterConfig{
			Limit:                  getEnvInt("IP_RATE_LIMIT"),
			MaxBurst:               getEnvInt("IP_RATE_MAX_BURST"),
			CleanupIntervalSeconds: getEnvInt("IP_RATE_CLEANUP_INTERVAL"),
			IPIdleLifetimeSeconds:  getEnvInt("IP_RATE_IDLE_LIFETIME"),
		},
		S3: S3Config{
			Endpoint:      getEnvString("S3_ENDPOINT"),
			AccessKey:     getEnvString("S3_ACCESS_KEY"),
			SecretKey:     getEnvString("S3_SECRET_KEY"),
			Bucket:        getEnvString("S3_BUCKET"),
			Region:        getOptionalString("S3_REGION", "us-east-1"),
			UseSSL:        getOptionalBool("S3_USE_SSL", false),
			PublicBaseURL: getOptionalString("S3_PUBLIC_BASE_URL", "/media"),
		},
		Limits: LimitsConfig{
			NicknameMaxLength: getOptionalInt("NICKNAME_MAX_LENGTH", defaultNicknameMaxLength),
			BioMaxLength:      getOptionalInt("BIO_MAX_LENGTH", defaultBioMaxLength),
			PhotoMaxBytes:     getOptionalInt64("PHOTO_MAX_BYTES", DefaultPhotoMaxBytes),
		},
		Avatar: AvatarConfig{
			Size:               getOptionalInt("AVATAR_SIZE_PX", DefaultAvatarSize),
			JPEGQuality:        getOptionalInt("AVATAR_JPEG_QUALITY", DefaultAvatarJPEGQuality),
			MaxSourcePixels:    getOptionalInt64("AVATAR_MAX_SOURCE_PIXELS", DefaultAvatarMaxSourcePixels),
			MaxSourceDimension: getOptionalInt("AVATAR_MAX_SOURCE_DIMENSION", DefaultAvatarMaxSourceDimension),
		},
	}

	if cfg.MaxRequestBodyBytes <= 0 {
		addInvalid("MAX_REQUEST_BODY_BYTES must be greater than zero")
	}
	if cfg.Limits.PhotoMaxBytes <= 0 {
		addInvalid("PHOTO_MAX_BYTES must be greater than zero")
	}
	if cfg.Limits.NicknameMaxLength <= 0 {
		addInvalid("NICKNAME_MAX_LENGTH must be greater than zero")
	}
	if cfg.Limits.BioMaxLength <= 0 {
		addInvalid("BIO_MAX_LENGTH must be greater than zero")
	}
	if cfg.Limits.BioMaxLength > 2000 {
		addInvalid("BIO_MAX_LENGTH must not exceed 2000")
	}
	if cfg.Avatar.Size < 32 || cfg.Avatar.Size > 1024 {
		addInvalid("AVATAR_SIZE_PX must be between 32 and 1024")
	}
	if cfg.Avatar.JPEGQuality < 1 || cfg.Avatar.JPEGQuality > 100 {
		addInvalid("AVATAR_JPEG_QUALITY must be between 1 and 100")
	}
	if cfg.Avatar.MaxSourcePixels <= 0 {
		addInvalid("AVATAR_MAX_SOURCE_PIXELS must be greater than zero")
	}
	if cfg.Avatar.MaxSourceDimension <= 0 {
		addInvalid("AVATAR_MAX_SOURCE_DIMENSION must be greater than zero")
	}
	if cfg.RequestTimeoutSeconds <= 0 {
		addInvalid("REQUEST_TIMEOUT must be greater than zero")
	}
	if cfg.RateLimiter.Limit <= 0 || cfg.RateLimiter.MaxBurst <= 0 {
		addInvalid("IP_RATE_LIMIT and IP_RATE_MAX_BURST must be greater than zero")
	}
	if cfg.RateLimiter.CleanupIntervalSeconds <= 0 || cfg.RateLimiter.IPIdleLifetimeSeconds <= 0 {
		addInvalid("IP_RATE_CLEANUP_INTERVAL and IP_RATE_IDLE_LIFETIME must be greater than zero")
	}
	if cfg.S3.PublicBaseURL == "" {
		addInvalid("S3_PUBLIC_BASE_URL must not be empty")
	}

	if errMissing != nil {
		return nil, errMissing
	}
	if errInvalid != nil {
		return nil, errInvalid
	}

	return cfg, nil
}
