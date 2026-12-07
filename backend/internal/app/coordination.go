package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"securemeet/backend/internal/storage"
)

func (a *app) lockRoom(ctx context.Context, roomID string) (func(), error) {
	if a.store == nil {
		return func() {}, nil
	}
	return a.store.LockRoom(ctx, roomID)
}

func (a *app) loadRoomLocked(ctx context.Context, roomID string) error {
	if a.store == nil {
		return nil
	}
	state, err := a.store.LoadRoom(ctx, roomID)
	if err != nil || state == nil {
		return err
	}
	room := a.rooms[roomID]
	if room == nil {
		room = &meetingRoom{roomID: roomID, listeners: make(map[*roomListener]struct{})}
		a.rooms[roomID] = room
	}
	room.hostUserID, room.creatorUserID, room.hostToken = state.HostUserID, state.CreatorUserID, state.HostToken
	room.participants, room.connections, room.knockQueue = state.Participants, state.Connections, state.KnockQueue
	room.messages, room.screenShareOwner = state.Messages, state.ScreenShareOwner
	if room.participants == nil {
		room.participants = make(map[string]map[string]any)
	}
	if room.connections == nil {
		room.connections = make(map[string]string)
	}
	if room.knockQueue == nil {
		room.knockQueue = make(map[string]map[string]any)
	}
	if room.messages == nil {
		room.messages = []map[string]any{}
	}
	return nil
}

func (a *app) saveRoomLocked(ctx context.Context, roomID string) error {
	if a.store == nil {
		return nil
	}
	room := a.rooms[roomID]
	if room == nil {
		return a.store.SaveRoom(ctx, roomID, nil)
	}
	return a.store.SaveRoom(ctx, roomID, &storage.RoomState{
		RoomID: room.roomID, HostUserID: room.hostUserID, CreatorUserID: room.creatorUserID,
		HostToken: room.hostToken, Participants: room.participants, Connections: room.connections,
		KnockQueue: room.knockQueue, Messages: room.messages, ScreenShareOwner: room.screenShareOwner,
	})
}

func (a *app) saveSession(ctx context.Context, session *meetingSession) error {
	if a.store == nil {
		return nil
	}
	return a.store.SaveSession(ctx, &storage.SessionState{
		SessionID: session.SessionID, Title: session.Title, CandidateName: session.CandidateName,
		CreatedBy: session.CreatedBy, CreatedAt: session.CreatedAt, AllowedRoles: session.AllowedRoles,
		Settings: session.Settings, PasscodeHash: session.PasscodeHash,
	})
}

func (a *app) loadSession(ctx context.Context, sessionID string) (*meetingSession, error) {
	if a.store == nil {
		return nil, nil
	}
	state, err := a.store.LoadSession(ctx, sessionID)
	if err != nil || state == nil {
		return nil, err
	}
	return &meetingSession{
		SessionID: state.SessionID, Title: state.Title, CandidateName: state.CandidateName,
		CreatedBy: state.CreatedBy, CreatedAt: state.CreatedAt, AllowedRoles: state.AllowedRoles,
		Settings: state.Settings, PasscodeHash: state.PasscodeHash,
	}, nil
}

func (a *app) startRedisEvents() error {
	if a.store == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	pubsub, err := a.store.SubscribeRoomEvents(ctx)
	if err != nil {
		cancel()
		return err
	}
	a.redisEventsCancel = cancel
	go func() {
		defer pubsub.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case message, ok := <-pubsub.Channel():
				if !ok {
					return
				}
				var envelope storage.RoomEventEnvelope
				if json.Unmarshal([]byte(message.Payload), &envelope) != nil ||
					envelope.RoomID == "" || envelope.Origin == a.instanceID || len(envelope.Event) == 0 {
					continue
				}
				a.mu.Lock()
				room := a.rooms[envelope.RoomID]
				if room != nil {
					event := map[string]any{}
					if json.Unmarshal(envelope.Event, &event) == nil {
						for listener := range room.listeners {
							if envelope.UserID != "" && listener.userID != envelope.UserID ||
								envelope.ConnectionID != "" && listener.connectionID != envelope.ConnectionID {
								continue
							}
							a.sendToListenerLocked(listener, event)
						}
					}
				}
				a.mu.Unlock()
			}
		}
	}()
	return nil
}

func (a *app) publishRoomEventLocked(room *meetingRoom, event map[string]any, userID, connectionID string) {
	if a.store == nil {
		return
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	payload, err := json.Marshal(storage.RoomEventEnvelope{
		RoomID: room.roomID, Origin: a.instanceID, UserID: userID,
		ConnectionID: connectionID, Event: data,
	})
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := a.store.PublishRoomEvent(ctx, payload); err != nil {
			fmt.Printf("Redis room event publish failed: %v\n", err)
		}
	}()
}
