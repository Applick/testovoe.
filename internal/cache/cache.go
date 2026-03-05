package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client *redis.Client
}

func NewRedisCache(addr, password string, db int) *RedisCache {
	return &RedisCache{
		client: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       db,
		}),
	}
}

func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *RedisCache) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, data, ttl).Err()
}

func (c *RedisCache) GetJSON(ctx context.Context, key string, out any) (bool, error) {
	data, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, err
	}
	return true, nil
}

func TeamTasksCacheKey(teamID int64, status *string, assigneeID *int64, page, limit int) string {
	s := "all"
	if status != nil {
		s = *status
	}
	a := "all"
	if assigneeID != nil {
		a = fmt.Sprintf("%d", *assigneeID)
	}
	return fmt.Sprintf("tasks:team:%d:status:%s:assignee:%s:page:%d:limit:%d", teamID, s, a, page, limit)
}

func (c *RedisCache) InvalidateTeamTasks(ctx context.Context, teamID int64) error {
	pattern := fmt.Sprintf("tasks:team:%d:*", teamID)
	iter := c.client.Scan(ctx, 0, pattern, 100).Iterator()
	keys := make([]string, 0, 128)
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
		if len(keys) < 128 {
			continue
		}
		if err := c.client.Unlink(ctx, keys...).Err(); err != nil {
			return err
		}
		keys = keys[:0]
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) > 0 {
		if err := c.client.Unlink(ctx, keys...).Err(); err != nil {
			return err
		}
	}
	return nil
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}
