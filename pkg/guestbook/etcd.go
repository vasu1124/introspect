package guestbook

import (
	"context"
	"encoding/json"

	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/logger"
	etcdv3 "go.etcd.io/etcd/client/v3"
)

// etcdPrefix keeps guestbook keys apart from anything else stored in etcd.
// Keys look like "guestbook/2026-12-05T10:00:00.123456789Z", so sorting by
// key is sorting by time.
const etcdPrefix = "guestbook/"

type etcdBackend struct {
	client *etcdv3.Client
}

func newEtcdBackend(config *viper.Viper, username, password string) (*etcdBackend, error) {
	var etcdConfig etcdv3.Config
	if err := config.Unmarshal(&etcdConfig); err != nil {
		return nil, err
	}
	etcdConfig.Username = username
	etcdConfig.Password = password

	client, err := etcdv3.New(etcdConfig)
	if err != nil {
		return nil, err
	}
	logger.Log.Info("[guestbook] connected to etcd", "endpoints", etcdConfig.Endpoints)
	return &etcdBackend{client: client}, nil
}

func (b *etcdBackend) Insert(ctx context.Context, entry Entry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	key := etcdPrefix + entry.Date.UTC().Format("2006-01-02T15:04:05.000000000Z")
	_, err = b.client.Put(ctx, key, string(data))
	return err
}

func (b *etcdBackend) Entries(ctx context.Context) ([]Entry, error) {
	resp, err := b.client.Get(ctx, etcdPrefix,
		etcdv3.WithPrefix(),
		etcdv3.WithSort(etcdv3.SortByKey, etcdv3.SortDescend)) // newest first
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		var entry Entry
		if err := json.Unmarshal(kv.Value, &entry); err != nil {
			logger.Log.Error(err, "[guestbook] etcd unmarshal error", "key", string(kv.Key))
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (b *etcdBackend) Close() error {
	return b.client.Close()
}
