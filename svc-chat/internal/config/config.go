package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// DefaultMaxRequestBodyBytes is the default maximum size of a JSON request body.
const DefaultMaxRequestBodyBytes int64 = 1 << 20

// DefaultWSEventChannel is the Redis Pub/Sub channel used to fan out WebSocket
// events between svc-chat instances.
const DefaultWSEventChannel = "chat:ws:events"

// DefaultMetricsPort is the port serving Prometheus metrics.
const DefaultMetricsPort = "9090"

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

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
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

type Config struct {
	Env                   string
	LogLevel              string
	Port                  string
	MetricsPort           string
	ProfileAddress        string
	MediaURL              string
	MediaInternalToken    string
	MediaTimeoutSeconds   int
	RequestTimeoutSeconds int
	MaxRequestBodyBytes   int64
	UserInfoCacheTTLHours int
	WSConnsPerIP          int
	WSTicketTTLSeconds    int
	WSEventChannel        string
	JWT                   JWTConfig
	DB                    DBConfig
	Redis                 RedisConfig
	Kafka                 KafkaConfig
	RateLimiter           RateLimiterConfig
}

func Load() (*Config, error) {
	var (
		errMissing error
		errNotInt  error
		errResult  error
	)

	getEnvString := func(key string) string {
		val, ok := os.LookupEnv(key)
		if !ok {
			if errMissing == nil {
				errMissing = fmt.Errorf("missing environment variables: %s", key)
			} else {
				errMissing = fmt.Errorf("%w, %s", errMissing, key)
			}
			return ""
		}
		return val
	}

	getEnvInt := func(key string) int {
		val, ok := os.LookupEnv(key)
		if !ok {
			if errMissing == nil {
				errMissing = fmt.Errorf("missing environment variables: %s", key)
			} else {
				errMissing = fmt.Errorf("%w, %s", errMissing, key)
			}
			return 0
		}

		valInt, err := strconv.Atoi(val)
		if err != nil {
			if errNotInt == nil {
				errNotInt = fmt.Errorf("environment variables must be integer: %s", val)
			} else {
				errNotInt = fmt.Errorf("%w, %s", errNotInt, val)
			}
			return 0
		}

		return valInt
	}

	getOptionalEnvInt64 := func(key string, defaultValue int64) int64 {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}

		val = strings.TrimSpace(val)
		valInt, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			if errNotInt == nil {
				errNotInt = fmt.Errorf("environment variables must be integer: %s", val)
			} else {
				errNotInt = fmt.Errorf("%w, %s", errNotInt, val)
			}
			return defaultValue
		}

		return valInt
	}

	getOptionalEnvInt := func(key string, defaultValue int) int {
		return int(getOptionalEnvInt64(key, int64(defaultValue)))
	}

	getOptionalEnvString := func(key, defaultValue string) string {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}
		return strings.TrimSpace(val)
	}

	cfg := &Config{
		Env:                   getEnvString("ENV"),
		LogLevel:              os.Getenv("LOG_LEVEL"),
		Port:                  getEnvString("PORT"),
		MetricsPort:           getOptionalEnvString("METRICS_PORT", DefaultMetricsPort),
		ProfileAddress:        getEnvString("PROFILE_GRPC_URL"),
		MediaURL:              getEnvString("MEDIA_URL"),
		MediaInternalToken:    getEnvString("MEDIA_INTERNAL_TOKEN"),
		MediaTimeoutSeconds:   getOptionalEnvInt("MEDIA_TIMEOUT", 30),
		RequestTimeoutSeconds: getEnvInt("REQUEST_TIMEOUT"),
		MaxRequestBodyBytes:   getOptionalEnvInt64("MAX_REQUEST_BODY_BYTES", DefaultMaxRequestBodyBytes),
		UserInfoCacheTTLHours: getEnvInt("LOGIN_CACHE_TTL"),
		WSConnsPerIP:          getEnvInt("WSCONNS_PER_IP"),
		WSTicketTTLSeconds:    getOptionalEnvInt("WS_TICKET_TTL_SECONDS", 30),
		WSEventChannel:        getOptionalEnvString("WS_EVENT_CHANNEL", DefaultWSEventChannel),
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
		Redis: RedisConfig{
			Host:     getEnvString("REDIS_HOST"),
			Port:     getEnvString("REDIS_PORT"),
			Password: getEnvString("REDIS_PASSWORD"),
			DB:       getEnvInt("REDIS_DB"),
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
	}
	if errMissing != nil {
		errResult = errMissing
	}

	if errNotInt != nil {
		if errResult == nil {
			errResult = errNotInt
		} else {
			errResult = fmt.Errorf("%w; %w", errResult, errNotInt)
		}
	}

	if cfg.MaxRequestBodyBytes <= 0 {
		errInvalidValue := fmt.Errorf("MAX_REQUEST_BODY_BYTES must be greater than zero")
		if errResult == nil {
			errResult = errInvalidValue
		} else {
			errResult = fmt.Errorf("%w; %w", errResult, errInvalidValue)
		}
	}

	if cfg.MediaTimeoutSeconds <= 0 {
		errInvalidValue := fmt.Errorf("MEDIA_TIMEOUT must be greater than zero")
		if errResult == nil {
			errResult = errInvalidValue
		} else {
			errResult = fmt.Errorf("%w; %w", errResult, errInvalidValue)
		}
	}

	if errResult != nil {
		return nil, errResult
	}

	return cfg, nil
}
