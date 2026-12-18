package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const DefaultMetricsPort = "9090"

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

type JWTConfig struct {
	SecretKey        string
	Issuer           string
	Audience         string
	AccessTTLMinutes int
}

// RefreshConfig describes the refresh-token side of the auth flow: the
// HttpOnly cookie that carries the opaque refresh token and the Redis TTLs
// of the sessions behind it.
type RefreshConfig struct {
	CookieName   string
	CookiePath   string
	TTLDays      int
	GraceSeconds int
}

func (c RefreshConfig) TTL() time.Duration {
	return time.Duration(c.TTLDays) * 24 * time.Hour
}

func (c RefreshConfig) GraceTTL() time.Duration {
	return time.Duration(c.GraceSeconds) * time.Second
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

type RateLimitRuleConfig struct {
	RPS   int
	Burst int
}

type AuthRateLimitConfig struct {
	LoginIPPerMinute    int
	LoginIPBurst        int
	LoginKeyPerMinute   int
	LoginKeyBurst       int
	RegisterIPPerMinute int
	RegisterIPBurst     int
	RefreshIPPerMinute  int
	RefreshIPBurst      int
}

type RateLimiterConfig struct {
	Read           RateLimitRuleConfig
	Write          RateLimitRuleConfig
	Auth           AuthRateLimitConfig
	RedisKeyPrefix string
}

type OutboxConfig struct {
	PollIntervalMillis int
	BatchSize          int
}

type CredConfig struct {
	LoginChars     string
	MaxLoginLength int
	MinLoginLength int
	PwdChars       string
	MaxPwdLength   int
	MinPwdLength   int
}

type Config struct {
	Env         string
	LogLevel    string
	RestPort    string
	GrpcPort    string
	MetricsPort string
	DB          DBConfig
	JWT         JWTConfig
	Refresh     RefreshConfig
	Redis       RedisConfig
	Kafka       KafkaConfig
	RateLimiter RateLimiterConfig
	Outbox      OutboxConfig
	Cred        CredConfig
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

	getEnvIntOrDefault := func(key string, defaultValue int) int {
		val, ok := os.LookupEnv(key)
		if !ok || val == "" {
			return defaultValue
		}

		valInt, err := strconv.Atoi(val)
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

	// Optional string: missing or empty is valid and yields "".
	getEnvStringOptional := func(key string) string {
		val, _ := os.LookupEnv(key)
		return val
	}

	getEnvStringOrDefault := func(key, defaultValue string) string {
		val, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(val) == "" {
			return defaultValue
		}
		return strings.TrimSpace(val)
	}

	cfg := &Config{
		Env:         getEnvString("ENV"),
		LogLevel:    os.Getenv("LOG_LEVEL"),
		RestPort:    getEnvString("REST_PORT"),
		GrpcPort:    getEnvString("GRPC_PORT"),
		MetricsPort: getEnvStringOrDefault("METRICS_PORT", DefaultMetricsPort),
		DB: DBConfig{
			Host:     getEnvString("DB_HOST"),
			Port:     getEnvString("DB_PORT"),
			User:     getEnvString("POSTGRES_USER"),
			Password: getEnvString("POSTGRES_PASSWORD"),
			DBName:   getEnvString("POSTGRES_DB"),
		},
		JWT: JWTConfig{
			SecretKey:        getEnvString("JWT_SECRET"),
			Issuer:           getEnvString("JWT_ISSUER"),
			Audience:         getEnvString("JWT_AUDIENCE"),
			AccessTTLMinutes: getEnvInt("JWT_ACCESS_TTL_MINUTES"),
		},
		Refresh: RefreshConfig{
			CookieName:   getEnvString("REFRESH_COOKIE"),
			CookiePath:   getEnvString("COOKIE_PATH"),
			TTLDays:      getEnvInt("REFRESH_TTL_DAYS"),
			GraceSeconds: getEnvInt("REFRESH_GRACE_SECONDS"),
		},
		Redis: RedisConfig{
			Host:     getEnvString("REDIS_HOST"),
			Port:     getEnvString("REDIS_PORT"),
			Password: getEnvStringOptional("REDIS_PASSWORD"),
			DB:       getEnvIntOrDefault("REDIS_DB", 0),
		},
		Kafka: KafkaConfig{
			Host: getEnvString("KAFKA_HOST"),
			Port: getEnvString("KAFKA_PORT"),
		},
		RateLimiter: RateLimiterConfig{
			Read: RateLimitRuleConfig{
				RPS:   getEnvIntOrDefault("RATE_LIMIT_READ_RPS", 20),
				Burst: getEnvIntOrDefault("RATE_LIMIT_READ_BURST", 40),
			},
			Write: RateLimitRuleConfig{
				RPS:   getEnvIntOrDefault("RATE_LIMIT_WRITE_RPS", 2),
				Burst: getEnvIntOrDefault("RATE_LIMIT_WRITE_BURST", 10),
			},
			Auth: AuthRateLimitConfig{
				LoginIPPerMinute:    getEnvIntOrDefault("RATE_LIMIT_AUTH_LOGIN_IP_PER_MINUTE", 60),
				LoginIPBurst:        getEnvIntOrDefault("RATE_LIMIT_AUTH_LOGIN_IP_BURST", 20),
				LoginKeyPerMinute:   getEnvIntOrDefault("RATE_LIMIT_AUTH_LOGIN_KEY_PER_MINUTE", 5),
				LoginKeyBurst:       getEnvIntOrDefault("RATE_LIMIT_AUTH_LOGIN_KEY_BURST", 3),
				RegisterIPPerMinute: getEnvIntOrDefault("RATE_LIMIT_AUTH_REGISTER_IP_PER_MINUTE", 20),
				RegisterIPBurst:     getEnvIntOrDefault("RATE_LIMIT_AUTH_REGISTER_IP_BURST", 5),
				RefreshIPPerMinute:  getEnvIntOrDefault("RATE_LIMIT_AUTH_REFRESH_IP_PER_MINUTE", 120),
				RefreshIPBurst:      getEnvIntOrDefault("RATE_LIMIT_AUTH_REFRESH_IP_BURST", 30),
			},
			RedisKeyPrefix: getEnvStringOrDefault("RATE_LIMIT_REDIS_KEY_PREFIX", "ratelimit:svc-sso:"),
		},
		Outbox: OutboxConfig{
			PollIntervalMillis: getEnvIntOrDefault("OUTBOX_POLL_INTERVAL_MS", 200),
			BatchSize:          getEnvIntOrDefault("OUTBOX_BATCH_SIZE", 100),
		},
		Cred: CredConfig{
			LoginChars:     getEnvString("CRED_LOGIN_CHARS"),
			MaxLoginLength: getEnvInt("CRED_MAX_LOGIN_LENGTH"),
			MinLoginLength: getEnvInt("CRED_MIN_LOGIN_LENGTH"),
			PwdChars:       getEnvString("CRED_PASSWORD_CHARS"),
			MaxPwdLength:   getEnvInt("CRED_MAX_PASSWORD_LENGTH"),
			MinPwdLength:   getEnvInt("CRED_MIN_PASSWORD_LENGTH"),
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

	validatePositive := func(name string, value int) {
		if value <= 0 {
			invalid := fmt.Errorf("%s must be greater than zero", name)
			if errResult == nil {
				errResult = invalid
			} else {
				errResult = fmt.Errorf("%w; %w", errResult, invalid)
			}
		}
	}
	validatePositive("RATE_LIMIT_READ_RPS", cfg.RateLimiter.Read.RPS)
	validatePositive("RATE_LIMIT_READ_BURST", cfg.RateLimiter.Read.Burst)
	validatePositive("RATE_LIMIT_WRITE_RPS", cfg.RateLimiter.Write.RPS)
	validatePositive("RATE_LIMIT_WRITE_BURST", cfg.RateLimiter.Write.Burst)
	validatePositive("RATE_LIMIT_AUTH_LOGIN_IP_PER_MINUTE", cfg.RateLimiter.Auth.LoginIPPerMinute)
	validatePositive("RATE_LIMIT_AUTH_LOGIN_IP_BURST", cfg.RateLimiter.Auth.LoginIPBurst)
	validatePositive("RATE_LIMIT_AUTH_LOGIN_KEY_PER_MINUTE", cfg.RateLimiter.Auth.LoginKeyPerMinute)
	validatePositive("RATE_LIMIT_AUTH_LOGIN_KEY_BURST", cfg.RateLimiter.Auth.LoginKeyBurst)
	validatePositive("RATE_LIMIT_AUTH_REGISTER_IP_PER_MINUTE", cfg.RateLimiter.Auth.RegisterIPPerMinute)
	validatePositive("RATE_LIMIT_AUTH_REGISTER_IP_BURST", cfg.RateLimiter.Auth.RegisterIPBurst)
	validatePositive("RATE_LIMIT_AUTH_REFRESH_IP_PER_MINUTE", cfg.RateLimiter.Auth.RefreshIPPerMinute)
	validatePositive("RATE_LIMIT_AUTH_REFRESH_IP_BURST", cfg.RateLimiter.Auth.RefreshIPBurst)
	if cfg.RateLimiter.RedisKeyPrefix == "" {
		invalid := fmt.Errorf("RATE_LIMIT_REDIS_KEY_PREFIX must not be empty")
		if errResult == nil {
			errResult = invalid
		} else {
			errResult = fmt.Errorf("%w; %w", errResult, invalid)
		}
	}

	if errResult != nil {
		return nil, errResult
	}

	return cfg, nil
}
