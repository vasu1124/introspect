package guestbook

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/logger"
)

// valkeyList is the Valkey list holding all entries, newest at the head.
const valkeyList = "guestbook"

type valkeyBackend struct {
	client *redis.Client
}

func newValkeyBackend(config *viper.Viper) (*valkeyBackend, error) {
	addr := config.GetString("ValkeyAddr")
	if addr == "" {
		addr = "valkey:6379"
	}

	// Valkey speaks the Redis protocol, so we use the Redis client.
	client := redis.NewClient(&redis.Options{Addr: addr})

	// NewClient does not connect yet; Ping checks the server is reachable.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}

	logger.Log.Info("[guestbook] connected to Valkey", "addr", addr)
	return &valkeyBackend{client: client}, nil
}

func (b *valkeyBackend) Insert(ctx context.Context, entry Entry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return b.client.LPush(ctx, valkeyList, string(data)).Err() // push to the head
}

func (b *valkeyBackend) Entries(ctx context.Context) ([]Entry, error) {
	vals, err := b.client.LRange(ctx, valkeyList, 0, -1).Result()
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(vals))
	for _, v := range vals {
		var entry Entry
		if err := json.Unmarshal([]byte(v), &entry); err != nil {
			logger.Log.Error(err, "[guestbook] valkey unmarshal error")
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (b *valkeyBackend) Close() error {
	return b.client.Close()
}
