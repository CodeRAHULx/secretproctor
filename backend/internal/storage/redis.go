package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"securemeet/backend/internal/utils"
)

const roomEventsChannel = "securemeet:room-events"

type Redis struct {
	client *redis.Client
}

type RoomState struct {
	RoomID           string
	HostUserID       string
	CreatorUserID    string
	HostToken        string
	Participants     map[string]map[string]any
	Connections      map[string]string
	KnockQueue       map[string]map[string]any
	Messages         []map[string]any
	ScreenShareOwner string
}

type SessionState struct {
	SessionID     string
	Title         string
	CandidateName string
	CreatedBy     any
	CreatedAt     string
	AllowedRoles  []string
	Settings      map[string]any
	PasscodeHash  string
}

type RoomEventEnvelope struct {
	RoomID       string          `json:"roomId"`
	Origin       string          `json:"origin"`
	UserID       string          `json:"userId,omitempty"`
	ConnectionID string          `json:"connectionId,omitempty"`
	Event        json.RawMessage `json:"event"`
}

func OpenRedis(address string) (*Redis, error) {
	options, err := redis.ParseURL(address)
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_URL: %w", err)
	}
	client := redis.NewClient(options)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("Redis is configured but unavailable: %w", err)
	}
	return &Redis{client: client}, nil
}

func (s *Redis) Close() error {
	if s == nil {
		return nil
	}
	return s.client.Close()
}

// Ping verifies Redis connectivity for readiness checks.
func (s *Redis) Ping(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.client.Ping(ctx).Err()
}

func (s *Redis) LockRoom(ctx context.Context, roomID string) (func(), error) {
	if s == nil {
		return func() {}, nil
	}
	key := "securemeet:room-lock:" + roomID
	token := randomToken()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	retryTimer := time.NewTimer(50 * time.Millisecond)
	defer retryTimer.Stop()
	for {
		acquired, err := s.client.SetNX(ctx, key, token, time.Minute).Result()
		if err != nil {
			return nil, err
		}
		if acquired {
			return func() {
				unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				_ = s.client.Eval(unlockCtx, `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`, []string{key}, token).Err()
			}, nil
		}
		if !retryTimer.Stop() {
			select {
			case <-retryTimer.C:
			default:
			}
		}
		retryTimer.Reset(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, errors.New("room coordination lock timed out")
		case <-retryTimer.C:
		}
	}
}

func (s *Redis) LoadRoom(ctx context.Context, roomID string) (*RoomState, error) {
	data, err := s.client.Get(ctx, "securemeet:room:"+roomID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state RoomState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (s *Redis) SaveRoom(ctx context.Context, roomID string, state *RoomState) error {
	key := "securemeet:room:" + roomID
	if state == nil {
		return s.client.Del(ctx, key).Err()
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, key, data, 0).Err()
}

func (s *Redis) SaveSession(ctx context.Context, state *SessionState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, "securemeet:session:"+state.SessionID, data, 0).Err()
}

func (s *Redis) LoadSession(ctx context.Context, sessionID string) (*SessionState, error) {
	data, err := s.client.Get(ctx, "securemeet:session:"+sessionID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state SessionState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (s *Redis) SubscribeRoomEvents(ctx context.Context) (*redis.PubSub, error) {
	pubsub := s.client.Subscribe(ctx, roomEventsChannel)
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, err
	}
	return pubsub, nil
}

func (s *Redis) PublishRoomEvent(ctx context.Context, payload []byte) error {
	return s.client.Publish(ctx, roomEventsChannel, payload).Err()
}

func randomToken() string {
	return utils.RandomID(16)
}
