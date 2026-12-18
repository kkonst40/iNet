package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	"github.com/redis/go-redis/v9"
)

func SetupDB(user, pwd, host, port, dbName string) (*pgxpool.Pool, error) {
	dbURL := fmt.Sprintf("postgres://%s:%s@%s:%s/%s",
		user, pwd, host, port, dbName)

	poolCfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", sanitizeConnectionError(err, pwd))
	}

	poolCfg.MaxConns = 25
	poolCfg.MinConns = 5
	poolCfg.MaxConnLifetime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create database client: %w", sanitizeConnectionError(err, pwd))
	}

	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, fmt.Errorf(
			"connect to database %s:%s/%s: %w",
			host,
			port,
			dbName,
			sanitizeConnectionError(err, pwd),
		)
	}

	return pool, nil
}

func SetupRedis(host, port, password string, db int) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       db,
	})
	client.AddHook(metrics.NewRedisHook())
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf(
			"connect to redis %s:%s: %w",
			host,
			port,
			sanitizeConnectionError(err, password),
		)
	}

	return client, nil
}

func sanitizeConnectionError(err error, secret string) error {
	if err == nil {
		return nil
	}

	message := err.Error()
	for _, secretVariant := range secretVariants(secret) {
		message = strings.ReplaceAll(message, secretVariant, "[REDACTED]")
	}

	return errors.New(message)
}

func secretVariants(secret string) []string {
	if secret == "" {
		return nil
	}

	variants := []string{
		secret,
		url.QueryEscape(secret),
		url.PathEscape(secret),
	}

	unique := make([]string, 0, len(variants))
	seen := make(map[string]struct{}, len(variants))
	for _, variant := range variants {
		if variant == "" {
			continue
		}
		if _, ok := seen[variant]; ok {
			continue
		}
		seen[variant] = struct{}{}
		unique = append(unique, variant)
	}

	return unique
}
