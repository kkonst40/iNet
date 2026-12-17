package cache

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
	"github.com/redis/go-redis/v9"
)

const userInfoKeyPrefix = "user_info:"

// Entries written before avatar_url was added are missing that field. They
// are treated as cache misses and rewritten even when revision has not
// changed, so the cache upgrades itself on first access.
const upsertUserInfoLua = `
local exists = redis.call('EXISTS', KEYS[1])
local hasAvatar = redis.call('HEXISTS', KEYS[1], 'avatar_url')
local current = tonumber(redis.call('HGET', KEYS[1], 'revision') or '0')
if exists == 0 or hasAvatar == 0 or tonumber(ARGV[4]) > current then
  redis.call('HSET', KEYS[1],
    'login', ARGV[1],
    'nickname', ARGV[2],
    'avatar_url', ARGV[3],
    'revision', ARGV[4])
  redis.call('EXPIRE', KEYS[1], ARGV[5])
  return 1
end
return 0
`

type RedisUserInfoCache struct {
	client    *redis.Client
	ttl       time.Duration
	keyPrefix string
}

func NewRedisUserInfoCache(client *redis.Client, ttl time.Duration) *RedisUserInfoCache {
	return &RedisUserInfoCache{
		client:    client,
		ttl:       ttl,
		keyPrefix: userInfoKeyPrefix,
	}
}

func (c *RedisUserInfoCache) GetUserInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	result := make(map[uuid.UUID]model.UserInfo, len(userIDs))

	if c == nil || c.client == nil || len(userIDs) == 0 {
		return result, nil
	}

	pipe := c.client.Pipeline()
	commands := make([]*redis.MapStringStringCmd, len(userIDs))
	for i, id := range userIDs {
		commands[i] = pipe.HGetAll(ctx, c.formatKey(id))
	}

	if _, err := pipe.Exec(ctx); err != nil {
		metrics.IncUserInfoCacheLookupError()
		return nil, err
	}

	for i, command := range commands {
		values, err := command.Result()
		if err != nil {
			return nil, err
		}
		if len(values) == 0 {
			continue
		}

		avatarURL, hasAvatar := values["avatar_url"]
		if !hasAvatar {
			// Old cache entry without the avatar field: force a refresh
			// from svc-profile instead of showing a stale incomplete user.
			continue
		}

		info := model.UserInfo{
			ID:        userIDs[i],
			Login:     values["login"],
			Nickname:  values["nickname"],
			AvatarURL: avatarURL,
		}
		if revision, err := strconv.ParseInt(values["revision"], 10, 64); err == nil {
			info.Revision = revision
		}
		if info.Login == "" && info.Nickname == "" {
			continue
		}

		result[userIDs[i]] = info
	}

	metrics.AddUserInfoCacheHits(len(result))
	metrics.AddUserInfoCacheMisses(len(userIDs) - len(result))

	return result, nil
}

func (c *RedisUserInfoCache) UpsertUserInfos(
	ctx context.Context,
	infos map[uuid.UUID]model.UserInfo,
) error {
	if c == nil || c.client == nil || len(infos) == 0 {
		return nil
	}

	ttlSeconds := int64(c.ttl / time.Second)
	if ttlSeconds <= 0 {
		ttlSeconds = 1
	}

	pipe := c.client.Pipeline()
	for id, info := range infos {
		pipe.Eval(
			ctx,
			upsertUserInfoLua,
			[]string{c.formatKey(id)},
			info.Login,
			info.Nickname,
			info.AvatarURL,
			info.Revision,
			ttlSeconds,
		)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		metrics.IncUserInfoCacheUpdate("error")
		slog.WarnContext(ctx, "user_info_cache_set_failed", "error", err)
		return err
	}

	metrics.IncUserInfoCacheUpdate("ok")

	return nil
}

func (c *RedisUserInfoCache) formatKey(id uuid.UUID) string {
	return fmt.Sprintf("%s%s", c.keyPrefix, id.String())
}
