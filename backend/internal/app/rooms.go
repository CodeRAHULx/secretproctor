package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"securemeet/backend/internal/utils"
	"securemeet/backend/internal/validation"
)

type meetingRoom struct {
	roomID           string
	hostUserID       string
	creatorUserID    string
	hostToken        string
	participants     map[string]map[string]any
	connections      map[string]string
	knockQueue       map[string]map[string]any
	messages         []map[string]any
	screenShareOwner string
	listeners        map[*roomListener]struct{}
}

type roomListener struct {
	userID       string
	connectionID string
	events       chan []byte
}

func (a *app) getOrCreateRoomLocked(roomID, creatorUserID, hostToken string) *meetingRoom {
	id := validation.NormalizeCode(roomID)
	room := a.rooms[id]
	if room == nil {
		room = &meetingRoom{
			roomID: id, hostUserID: creatorUserID, creatorUserID: creatorUserID, hostToken: hostToken,
			participants: make(map[string]map[string]any), connections: make(map[string]string),
			knockQueue: make(map[string]map[string]any), messages: []map[string]any{},
			listeners: make(map[*roomListener]struct{}),
		}
		a.rooms[id] = room
	}
	if creatorUserID != "" && room.creatorUserID == "" {
		room.creatorUserID, room.hostUserID = creatorUserID, creatorUserID
	}
	if hostToken != "" && room.hostToken == "" {
		room.hostToken = hostToken
	}
	return room
}

func (a *app) handleRoom(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := utils.DecodeJSON(w, r, &body); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad request"})
		return
	}
	roomID := utils.StringValue(body["roomId"])
	id := validation.NormalizeCode(roomID)
	if id == "" {
		utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Room ID is required"})
		return
	}

	release, err := a.lockRoom(r.Context(), id)
	if err != nil {
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Room coordination is unavailable"})
		return
	}
	defer release()
	a.mu.Lock()
	if err := a.loadRoomLocked(r.Context(), id); err != nil {
		a.mu.Unlock()
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Room coordination is unavailable"})
		return
	}
	defer func() {
		if err := a.saveRoomLocked(context.Background(), id); err != nil {
			log.Printf("Could not persist room %q: %v", id, err)
		}
		a.mu.Unlock()
	}()
	room := a.rooms[id]
	if r.URL.Path == "/api/room/join" {
		result := a.joinRoomLocked(id, body)
		utils.WriteJSON(w, http.StatusOK, result)
		return
	}
	if room == nil {
		utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Room not found"})
		return
	}

	switch r.URL.Path {
	case "/api/room/admit":
		user := a.sessionUser(r)
		if user != nil && user.ID != room.hostUserID {
			utils.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Only the host can admit participants"})
			return
		}
		guestID := utils.StringValue(body["guestUserId"])
		knock := room.knockQueue[guestID]
		if knock == nil {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Knock request not found"})
			return
		}
		action := utils.StringValue(body["action"])
		status := "denied"
		if action == "" || action == "admit" {
			status = "admitted"
		}
		knock["status"] = status
		a.broadcastToUserLocked(room, guestID, map[string]any{"type": "knock_response", "guestUserId": guestID, "status": status})
		a.broadcastToUserLocked(room, room.hostUserID, map[string]any{"type": "knock_queue_update", "knockQueue": room.knockList()})
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "status": status})
	case "/api/room/signal":
		signal, _ := body["signal"].(map[string]any)
		if signal == nil {
			utils.WriteJSON(w, http.StatusOK, map[string]any{"error": "Signal is required"})
			return
		}
		to := utils.StringValue(signal["to"])
		targetUserID := room.connections[to]
		event := map[string]any{"type": "webrtc_signal", "signal": map[string]any{
			"from": signal["from"], "to": signal["to"], "type": signal["type"], "data": signal["data"],
		}}
		sent := 0
		for listener := range room.listeners {
			if listener.connectionID == to || targetUserID != "" && listener.userID == targetUserID {
				if a.sendToListenerLocked(listener, event) {
					sent++
				}
			}
		}
		a.publishRoomEventLocked(room, event, "", to)
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "sent": sent})
	case "/api/room/chat":
		message, _ := body["message"].(map[string]any)
		if message == nil {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Message is required"})
			return
		}
		text, _ := message["text"].(string)
		if strings.TrimSpace(text) == "" || len(text) > 10000 {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Message text is required"})
			return
		}
		msg := map[string]any{
			"id": utils.RandomID(16), "senderId": message["senderId"], "senderName": utils.DefaultString(utils.StringValue(message["senderName"]), "Participant"),
			"senderPicture": utils.DefaultString(utils.StringValue(message["senderPicture"]), ""), "text": text,
			"timestamp": time.Now().Format("3:04 PM"),
		}
		room.messages = append(room.messages, msg)
		if len(room.messages) > 200 {
			room.messages = room.messages[len(room.messages)-200:]
		}
		a.broadcastLocked(room, map[string]any{"type": "chat_message", "message": msg})
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": msg})
	case "/api/room/screenshare":
		userID := utils.StringValue(body["userId"])
		isSharing, _ := body["isSharing"].(bool)
		p := room.participants[userID]
		if isSharing {
			room.screenShareOwner = userID
			if p != nil {
				p["screenSharing"] = true
			}
			name := "Participant"
			if p != nil {
				name = utils.DefaultString(utils.StringValue(p["name"]), name)
			}
			a.broadcastLocked(room, map[string]any{"type": "screen_share_started", "ownerUserId": userID, "ownerName": name, "participants": room.participantList()})
		} else {
			if room.screenShareOwner == userID {
				room.screenShareOwner = ""
			}
			if p != nil {
				p["screenSharing"] = false
			}
			a.broadcastLocked(room, map[string]any{"type": "screen_share_stopped", "ownerUserId": userID, "participants": room.participantList()})
		}
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
	case "/api/room/media":
		userID := utils.StringValue(body["userId"])
		if participant := room.participants[userID]; participant != nil {
			for _, key := range []string{"audioEnabled", "videoEnabled", "screenSharing"} {
				if value, ok := body[key].(bool); ok {
					participant[key] = value
				}
			}
			a.broadcastLocked(room, map[string]any{"type": "participant_updated", "participant": participant, "participants": room.participantList()})
		}
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
	case "/api/room/leave":
		userID := utils.StringValue(body["userId"])
		connectionID := utils.StringValue(body["connectionId"])
		delete(room.participants, userID)
		delete(room.knockQueue, userID)
		if room.connections[connectionID] == userID {
			delete(room.connections, connectionID)
		}
		if room.screenShareOwner == userID {
			room.screenShareOwner = ""
		}
		a.broadcastLocked(room, map[string]any{
			"type": "participant_left", "userId": userID, "connectionId": connectionID,
			"hostId": room.hostUserID, "participants": room.participantList(),
		})
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
	case "/api/room/end":
		hostID := utils.StringValue(body["hostUserId"])
		if user := a.sessionUser(r); user != nil && user.ID != hostID {
			utils.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Authorization failed: You are not the host"})
			return
		}
		if room.hostUserID != hostID {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Only the host can end the meeting"})
			return
		}
		a.broadcastLocked(room, map[string]any{"type": "meeting_ended", "hostUserId": hostID})
		delete(a.rooms, id)
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
	case "/api/room/transfer-host":
		currentID, newID := utils.StringValue(body["currentHostUserId"]), utils.StringValue(body["newHostUserId"])
		if user := a.sessionUser(r); user != nil && user.ID != currentID {
			utils.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Authorization failed: You are not the current host"})
			return
		}
		if room.hostUserID != currentID {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "Only the current host can transfer host role"})
			return
		}
		newHost := room.participants[newID]
		if newHost == nil {
			utils.WriteJSON(w, http.StatusOK, map[string]string{"error": "New host not found in meeting"})
			return
		}
		room.hostUserID = newID
		newHost["role"] = "host"
		if oldHost := room.participants[currentID]; oldHost != nil {
			oldHost["role"] = "participant"
		}
		a.broadcastLocked(room, map[string]any{"type": "host_transferred", "oldHostUserId": currentID, "newHostUserId": newID, "hostId": room.hostUserID, "participants": room.participantList()})
		utils.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
	default:
		utils.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "API endpoint not found: " + r.URL.Path})
	}
}

func (a *app) joinRoomLocked(id string, body map[string]any) map[string]any {
	room := a.getOrCreateRoomLocked(id, "", "")
	user, _ := body["user"].(map[string]any)
	if user == nil {
		return map[string]any{"error": "User ID and Connection ID required"}
	}
	userID, connectionID := utils.StringValue(user["userId"]), utils.StringValue(user["connectionId"])
	if userID == "" || connectionID == "" {
		return map[string]any{"error": "User ID and Connection ID required"}
	}
	if participant := room.participants[userID]; participant != nil && utils.StringValue(participant["connectionId"]) != connectionID {
		return map[string]any{
			"error":                "multi_tab_detected",
			"message":              "This account is already connected to this meeting in another tab or device. Please close the other session first.",
			"existingConnectionId": participant["connectionId"],
		}
	}

	hostToken := utils.StringValue(body["hostToken"])
	isHost := room.hostUserID != "" && room.hostUserID == userID ||
		room.creatorUserID != "" && room.creatorUserID == userID ||
		room.hostToken != "" && hostToken != "" && room.hostToken == hostToken ||
		room.hostUserID == "" && len(room.participants) == 0 && room.creatorUserID == ""
	if isHost {
		room.hostUserID, room.creatorUserID = userID, userID
	}

	if isHost || room.participants[userID] != nil {
		existing := room.participants[userID]
		role := "participant"
		eventType := "participant_reconnected"
		if isHost {
			role = "host"
		}
		if existing == nil {
			existing = map[string]any{"joinedAt": time.Now().UnixMilli()}
			eventType = "participant_joined"
		}
		updateParticipant(existing, user, userID, connectionID, role)
		room.participants[userID] = existing
		room.connections[connectionID] = userID
		delete(room.knockQueue, userID)
		a.broadcastLocked(room, map[string]any{"type": eventType, "participant": existing, "hostId": room.hostUserID, "participants": room.participantList()})
		return map[string]any{"status": "joined", "role": role, "hostId": room.hostUserID, "room": room.summary(), "user": existing}
	}

	if knock := room.knockQueue[userID]; knock != nil {
		status := strings.ToLower(utils.StringValue(knock["status"]))
		if status == "admitted" {
			delete(room.knockQueue, userID)
			participant := map[string]any{"joinedAt": time.Now().UnixMilli()}
			updateParticipant(participant, user, userID, connectionID, "participant")
			room.participants[userID] = participant
			room.connections[connectionID] = userID
			a.broadcastLocked(room, map[string]any{"type": "participant_joined", "participant": participant, "hostId": room.hostUserID, "participants": room.participantList()})
			return map[string]any{"status": "joined", "role": "participant", "hostId": room.hostUserID, "room": room.summary(), "user": participant}
		}
		if status == "denied" {
			return map[string]any{"status": "denied", "message": "The host has denied your request to join this meeting."}
		}
		knock["connectionId"] = connectionID
		return map[string]any{"status": "waiting_for_host", "role": "participant", "hostId": room.hostUserID, "message": "Asking to be let in...", "user": knock}
	}
	knock := map[string]any{
		"userId": userID, "connectionId": connectionID, "name": utils.DefaultString(utils.StringValue(user["name"]), "Participant"),
		"email": utils.StringValue(user["email"]), "picture": utils.StringValue(user["picture"]), "role": "participant",
		"status": "WAITING", "audioEnabled": user["audioEnabled"] != false,
		"videoEnabled": user["videoEnabled"] != false, "timestamp": time.Now().UnixMilli(),
	}
	room.knockQueue[userID] = knock
	a.broadcastToUserLocked(room, room.hostUserID, map[string]any{"type": "knock_request", "knock": knock, "knockQueue": room.knockList()})
	return map[string]any{"status": "waiting_for_host", "role": "participant", "hostId": room.hostUserID, "message": "Asking to be let in...", "user": knock}
}

func updateParticipant(participant, user map[string]any, userID, connectionID, role string) {
	participant["userId"], participant["connectionId"] = userID, connectionID
	participant["name"] = utils.DefaultString(utils.StringValue(user["name"]), utils.DefaultString(utils.StringValue(participant["name"]), "Participant"))
	participant["email"] = utils.DefaultString(utils.StringValue(user["email"]), utils.StringValue(participant["email"]))
	participant["picture"] = utils.DefaultString(utils.StringValue(user["picture"]), utils.StringValue(participant["picture"]))
	participant["role"], participant["status"] = role, "CONNECTED"
	participant["audioEnabled"] = user["audioEnabled"] != false
	participant["videoEnabled"] = user["videoEnabled"] != false
	if participant["screenSharing"] == nil {
		participant["screenSharing"] = false
	}
}

func (a *app) roomEvents(w http.ResponseWriter, r *http.Request) {
	roomID := validation.NormalizeCode(r.URL.Query().Get("roomId"))
	userID, connectionID := r.URL.Query().Get("userId"), r.URL.Query().Get("connectionId")
	if roomID == "" || userID == "" || connectionID == "" {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing roomId, userId, or connectionId"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	listener := &roomListener{userID: userID, connectionID: connectionID, events: make(chan []byte, 128)}
	release, err := a.lockRoom(r.Context(), roomID)
	if err != nil {
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Room coordination is unavailable"})
		return
	}
	a.mu.Lock()
	if err := a.loadRoomLocked(r.Context(), roomID); err != nil {
		a.mu.Unlock()
		release()
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Room coordination is unavailable"})
		return
	}
	room := a.getOrCreateRoomLocked(roomID, "", "")
	room.listeners[listener] = struct{}{}
	snapshot := room.summary()
	a.mu.Unlock()
	release()

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	a.writeSSE(w, map[string]any{"type": "room_snapshot", "hostId": snapshot["hostId"], "participants": snapshot["participants"], "knockQueue": snapshot["knockQueue"], "messages": snapshot["messages"], "screenShareOwner": snapshot["screenShareOwner"]})
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	defer func() {
		a.mu.Lock()
		if current := a.rooms[roomID]; current != nil {
			delete(current.listeners, listener)
		}
		a.mu.Unlock()
	}()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-listener.events:
			_, _ = w.Write(event)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func (a *app) broadcastLocked(room *meetingRoom, event map[string]any) {
	for listener := range room.listeners {
		a.sendToListenerLocked(listener, event)
	}
	a.publishRoomEventLocked(room, event, "", "")
}

func (a *app) broadcastToUserLocked(room *meetingRoom, userID string, event map[string]any) {
	for listener := range room.listeners {
		if listener.userID == userID {
			a.sendToListenerLocked(listener, event)
		}
	}
}

func (a *app) sendToListenerLocked(listener *roomListener, event map[string]any) bool {
	data, err := json.Marshal(event)
	if err != nil {
		return false
	}
	data = append(append([]byte("data: "), data...), []byte("\n\n")...)
	select {
	case listener.events <- data:
		return true
	default:
		return false
	}
}

func (a *app) writeSSE(w http.ResponseWriter, event map[string]any) {
	data, err := json.Marshal(event)
	if err == nil {
		_, _ = w.Write(append(append([]byte("data: "), data...), []byte("\n\n")...))
	}
}

func (room *meetingRoom) participantList() []map[string]any {
	out := make([]map[string]any, 0, len(room.participants))
	for _, participant := range room.participants {
		out = append(out, participant)
	}
	return out
}

func (room *meetingRoom) knockList() []map[string]any {
	out := make([]map[string]any, 0, len(room.knockQueue))
	for _, knock := range room.knockQueue {
		status := strings.ToLower(utils.StringValue(knock["status"]))
		if status == "waiting" || status == "pending" {
			out = append(out, knock)
		}
	}
	return out
}

func (room *meetingRoom) summary() map[string]any {
	return map[string]any{
		"roomId": room.roomID, "hostId": room.hostUserID,
		"participants": room.participantList(), "knockQueue": room.knockList(),
		"messages": room.messages, "screenShareOwner": room.screenShareOwner,
	}
}

var errInvalidRoom = errors.New("invalid room")
