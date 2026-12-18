package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

var validEnv = map[string]string{
	"ENV":                      "prod",
	"PORT":                     "8080",
	"PROFILE_GRPC_URL":         "profile:50051",
	"MEDIA_URL":                "http://media:8080",
	"MEDIA_INTERNAL_TOKEN":     "internal-token",
	"MEDIA_TIMEOUT":            "30",
	"REQUEST_TIMEOUT":          "15",
	"LOGIN_CACHE_TTL":          "24",
	"WSCONNS_PER_USER":         "5",
	"JWT_SECRET":               "super-secret",
	"JWT_ISSUER":               "issuer",
	"JWT_AUDIENCE":             "audience",
	"DB_HOST":                  "postgres",
	"DB_PORT":                  "5432",
	"POSTGRES_USER":            "chat",
	"POSTGRES_PASSWORD":        "chat-password",
	"POSTGRES_DB":              "chat",
	"REDIS_HOST":               "redis",
	"REDIS_PORT":               "6379",
	"REDIS_PASSWORD":           "redis-password",
	"REDIS_DB":                 "1",
	"KAFKA_HOST":               "kafka",
	"KAFKA_PORT":               "9092",
	"RATE_LIMIT_READ_RPS":      "20",
	"RATE_LIMIT_READ_BURST":    "40",
	"RATE_LIMIT_WRITE_RPS":     "2",
	"RATE_LIMIT_WRITE_BURST":   "10",
	"RATE_LIMIT_CONTENT_RPS":   "1",
	"RATE_LIMIT_CONTENT_BURST": "5",
	"RATE_LIMIT_HEAVY_RPS":     "1",
	"RATE_LIMIT_HEAVY_BURST":   "12",
}

func setValidEnv(t *testing.T) {
	t.Helper()

	for key, value := range validEnv {
		t.Setenv(key, value)
	}
}

func TestLoad_ValidEnvironment(t *testing.T) {
	setValidEnv(t)
	t.Setenv("MAX_REQUEST_BODY_BYTES", "")

	cfg, err := Load()
	require.NoError(t, err)

	require.Equal(t, "prod", cfg.Env)
	require.Equal(t, "8080", cfg.Port)
	require.Equal(t, "super-secret", cfg.JWT.SecretKey)
	require.Equal(t, "chat-password", cfg.DB.Password)
	require.Equal(t, 1, cfg.Redis.DB)
	require.Equal(t, 40, cfg.RateLimiter.Read.Burst)
	require.Equal(t, 10, cfg.RateLimiter.Write.Burst)
	require.Equal(t, 5, cfg.RateLimiter.Content.Burst)
	require.Equal(t, 12, cfg.RateLimiter.Heavy.Burst)
	require.Equal(t, 5, cfg.WSConnsPerUser)
	require.Equal(t, "ratelimit:svc-chat:", cfg.RateLimiter.RedisKeyPrefix)
	require.Equal(t, DefaultMaxRequestBodyBytes, cfg.MaxRequestBodyBytes)
}

func TestLoad_MaxRequestBodyBytesOverride(t *testing.T) {
	setValidEnv(t)
	t.Setenv("MAX_REQUEST_BODY_BYTES", "2048")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, int64(2048), cfg.MaxRequestBodyBytes)
}

func TestLoad_MaxRequestBodyBytesMustBePositive(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("MAX_REQUEST_BODY_BYTES", value)

			_, err := Load()
			require.ErrorContains(t, err, "MAX_REQUEST_BODY_BYTES must be greater than zero")
		})
	}
}

func TestLoad_MaxRequestBodyBytesMustBeInteger(t *testing.T) {
	setValidEnv(t)
	t.Setenv("MAX_REQUEST_BODY_BYTES", "not-a-number")

	_, err := Load()
	require.ErrorContains(t, err, "not-a-number")
}

func TestLoad_MissingRequiredVariable(t *testing.T) {
	setValidEnv(t)
	require.NoError(t, os.Unsetenv("PORT"))

	_, err := Load()
	require.ErrorContains(t, err, "PORT")
}

func TestLoad_InvalidInteger(t *testing.T) {
	setValidEnv(t)
	t.Setenv("REQUEST_TIMEOUT", "not-a-number")

	_, err := Load()
	require.ErrorContains(t, err, "not-a-number")
}

func TestLoad_EmptyValuesAreAccepted(t *testing.T) {
	setValidEnv(t)
	t.Setenv("JWT_SECRET", "")
	t.Setenv("ENV", "")

	cfg, err := Load()
	require.NoError(t, err)
	require.Empty(t, cfg.JWT.SecretKey)
	require.Empty(t, cfg.Env)
}

func TestLoad_UnknownEnvironmentIsReturnedAsIs(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ENV", "staging")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "staging", cfg.Env)
}

func TestLoad_WSEventChannelDefaults(t *testing.T) {
	setValidEnv(t)
	t.Setenv("WS_EVENT_CHANNEL", "")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, DefaultWSEventChannel, cfg.WSEventChannel)
}

func TestLoad_WSEventChannelOverride(t *testing.T) {
	setValidEnv(t)
	t.Setenv("WS_EVENT_CHANNEL", " custom:events ")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "custom:events", cfg.WSEventChannel)
}
