package main

import (
	"context"
	"net"
	"time"

	"github.com/livekit/psrpc"
	"github.com/redis/go-redis/v9"
)

const (
	pingEvery           = 3 * time.Second
	subscriptionSilence = 10 * time.Second
)

// PSRPC v0.7.1 calls Subscribe once and owns ReceiveMessage. Keep its
// ordinary commands on the original pool and give only Pub/Sub a deadline.
type subscriptionClient struct {
	redis.UniversalClient
	sub *redis.PubSub
}

func (c subscriptionClient) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	if len(channels) > 0 {
		// Match Client.Subscribe: go-redis records channels for reconnect.
		_ = c.sub.Subscribe(ctx, channels...)
	}
	return c.sub
}

type subscriptionConn struct{ net.Conn }

// ReceiveMessage clears the read deadline before each reply. Bound that
// wait so a silent connection fails even with no application traffic.
// go-redis treats this socket error as fatal and replays its channel set.
// ReceiveTimeout instead permits timeouts and can retain the stalled socket.
func (c subscriptionConn) SetReadDeadline(t time.Time) error {
	limit := time.Now().Add(subscriptionSilence)
	if t.IsZero() || t.After(limit) {
		t = limit
	}
	return c.Conn.SetReadDeadline(t)
}

func sipBus(rc redis.UniversalClient) (psrpc.MessageBus, func()) {
	single, ok := rc.(*redis.Client)
	if !ok {
		// Preserve the existing topology management for cluster and ring clients.
		return psrpc.NewRedisMessageBus(rc), func() {}
	}
	opt := *single.Options()
	dial := opt.Dialer
	opt.MinIdleConns = 0
	opt.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return subscriptionConn{conn}, nil
	}
	subscriber := redis.NewClient(&opt)
	ctx, cancel := context.WithCancel(context.Background())
	sub := subscriber.Subscribe(ctx)
	bus := psrpc.NewRedisMessageBus(subscriptionClient{rc, sub})
	go func() {
		ticker := time.NewTicker(pingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Ping writes to this subscription. PSRPC's single reader
				// consumes PONGs. Write errors trigger go-redis reconnect.
				_ = sub.Ping(ctx)
			}
		}
	}()
	return bus, func() { cancel(); _ = sub.Close(); _ = subscriber.Close() }
}
