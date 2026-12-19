package services

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"livepoll/internal/repository"
)

const clientBufferSize = 16

type pollSubscription struct {
	clients map[chan []byte]struct{}
	cancel  context.CancelFunc
	pubsub  *redis.PubSub
}

// Hub maintains one shared Redis pub/sub subscription per active poll
// and fans messages out to all connected SSE clients for that poll.
type Hub struct {
	redisClient    *redis.Client
	logger         *slog.Logger
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc

	mu    sync.Mutex
	polls map[string]*pollSubscription
	wg    sync.WaitGroup
}

func NewHub(redisClient *redis.Client, logger *slog.Logger) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{
		redisClient:    redisClient,
		logger:         logger,
		shutdownCtx:    ctx,
		shutdownCancel: cancel,
		polls:          make(map[string]*pollSubscription),
	}
}

func (h *Hub) Done() <-chan struct{} {
	return h.shutdownCtx.Done()
}

func (h *Hub) Subscribe(pollID string) (<-chan []byte, func()) {
	clientCh := make(chan []byte, clientBufferSize)

	h.mu.Lock()
	sub, exists := h.polls[pollID]
	if !exists {
		subCtx, subCancel := context.WithCancel(h.shutdownCtx)
		pubsub := h.redisClient.Subscribe(subCtx, repository.UpdatesChannel(pollID))
		// Wait briefly for Redis to confirm the subscription before returning.
		if _, err := pubsub.ReceiveTimeout(subCtx, 2*time.Second); err != nil {
			h.logger.Error("redis_subscribe_confirm_failed", "error", err, "poll_id", pollID)
		}
		sub = &pollSubscription{
			clients: make(map[chan []byte]struct{}),
			cancel:  subCancel,
			pubsub:  pubsub,
		}
		h.polls[pollID] = sub
		h.wg.Add(1)
		go h.runSubscription(pollID, subCtx, sub)
	}
	sub.clients[clientCh] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.removeClient(pollID, clientCh)
		})
	}
	return clientCh, unsubscribe
}

func (h *Hub) runSubscription(pollID string, ctx context.Context, sub *pollSubscription) {
	defer h.wg.Done()
	defer func() {
		_ = sub.pubsub.Close()
		h.mu.Lock()
		for ch := range sub.clients {
			close(ch)
			delete(sub.clients, ch)
		}
		if h.polls[pollID] == sub {
			delete(h.polls, pollID)
		}
		h.mu.Unlock()
	}()

	msgCh := sub.pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-msgCh:
			if !ok {
				return
			}
			h.broadcast(sub, []byte(msg.Payload))
		}
	}
}

func (h *Hub) broadcast(sub *pollSubscription, payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range sub.clients {
		select {
		case ch <- payload:
		default:
			h.logger.Warn("sse_client_buffer_full_dropped_event")
		}
	}
}

func (h *Hub) removeClient(pollID string, clientCh chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	sub, exists := h.polls[pollID]
	if !exists {
		return
	}
	if _, present := sub.clients[clientCh]; present {
		delete(sub.clients, clientCh)
		close(clientCh)
	}
	if len(sub.clients) == 0 {
		delete(h.polls, pollID)
		sub.cancel()
	}
}

func (h *Hub) Shutdown() {
	h.shutdownCancel()
	h.wg.Wait()
}
