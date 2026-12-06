package redis

import (
	"context"
	"errors"

	goredis "github.com/redis/go-redis/v9"
)

// Open builds a Redis client that honors caller deadlines.
func Open(url string) (*goredis.Client, error) {
	options, err := goredis.ParseURL(url)
	if err != nil {
		return nil, errors.New("invalid REDIS_URL")
	}
	options.ContextTimeoutEnabled = true
	return goredis.NewClient(options), nil
}

// Check adapts the Redis ping to the router's readiness probe.
func Check(client *goredis.Client) func(context.Context) error {
	return func(ctx context.Context) error {
		return client.Ping(ctx).Err()
	}
}
