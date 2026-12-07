package app

import (
	"net/http"
	"time"

	"securemeet/backend/internal/domain"
	"securemeet/backend/internal/service"
	"securemeet/backend/internal/utils"
	"securemeet/backend/internal/validation"
)

func (a *app) createSession(w http.ResponseWriter, r *http.Request) {
	var input domain.SessionPayload
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Bad request"})
		return
	}
	if err := validation.ValidatePasscode(input.Passcode); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
		return
	}
	user := a.sessionUser(r)
	id := validation.NormalizeCode(input.SessionID)
	if id == "" {
		id = utils.RandomMeetingCode()
	}
	creatorID := input.CreatorUserID
	if creatorID == "" && user != nil {
		creatorID = user.ID
	}
	if creatorID == "" {
		creatorID = "guest_" + utils.RandomID(8)
	}
	session := &meetingSession{
		SessionID: id, Title: utils.DefaultString(input.Title, "Secure Video Meeting"),
		Passcode: input.Passcode, CandidateName: utils.DefaultString(input.CandidateName, "Participant"),
		CreatedBy: user, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		AllowedRoles: []string{"candidate", "interviewer"},
		PasscodeHash: service.HashPasscode(a.cfg.SessionSecret, input.Passcode),
	}
	hostToken := "host_tok_" + utils.RandomID(16)
	if a.store != nil {
		release, err := a.lockRoom(r.Context(), id)
		if err != nil {
			utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "Room coordination is unavailable"})
			return
		}
		defer release()
	}
	a.mu.Lock()
	a.sessions[id] = session
	a.getOrCreateRoomLocked(id, creatorID, hostToken)
	if err := a.saveRoomLocked(r.Context(), id); err != nil {
		a.mu.Unlock()
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "Room coordination is unavailable"})
		return
	}
	if err := a.saveSession(r.Context(), session); err != nil {
		a.mu.Unlock()
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "Session coordination is unavailable"})
		return
	}
	a.mu.Unlock()
	publicSession := map[string]any{
		"sessionId": id, "title": session.Title, "passcodeRequired": session.Passcode != "",
		"candidateName": session.CandidateName, "createdBy": session.CreatedBy,
		"status": "ACTIVE", "createdAt": session.CreatedAt, "updatedAt": session.CreatedAt,
		"settings": map[string]any{
			"proctoringEnabled": true, "tabSwitchDetection": true, "clipboardGuards": true,
			"requireHostAdmission": true,
		},
		"hostToken": hostToken, "creatorUserId": creatorID,
	}
	utils.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "session": publicSession})
}

func (a *app) verifySession(w http.ResponseWriter, r *http.Request) {
	var input domain.SessionPayload
	if err := utils.DecodeJSON(w, r, &input); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, map[string]any{"authorized": false, "error": "Bad request"})
		return
	}
	id := validation.NormalizeCode(input.SessionID)
	if id == "" {
		utils.WriteJSON(w, http.StatusOK, map[string]any{"authorized": false, "error": "Please enter a valid meeting code or link."})
		return
	}
	sharedSession, err := a.loadSession(r.Context(), id)
	if err != nil {
		utils.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"authorized": false, "error": "Session coordination is unavailable"})
		return
	}
	a.mu.Lock()
	session := a.sessions[id]
	if session == nil {
		session = sharedSession
	}
	if session == nil {
		session = &meetingSession{
			SessionID: id, Title: "Live Video Meeting", CandidateName: utils.DefaultString(input.ParticipantName, "Participant"),
			CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), AllowedRoles: []string{"candidate", "interviewer"},
		}
		a.sessions[id] = session
	} else {
		a.sessions[id] = session
	}
	user := a.sessionUser(r)
	if session.PasscodeHash != "" && session.PasscodeHash != service.HashPasscode(a.cfg.SessionSecret, input.Passcode) ||
		session.PasscodeHash == "" && session.Passcode != "" && session.Passcode != input.Passcode {
		a.mu.Unlock()
		utils.WriteJSON(w, http.StatusForbidden, map[string]any{"authorized": false, "error": "Invalid meeting passcode."})
		return
	}
	role := utils.DefaultString(input.Role, "candidate")
	name := utils.DefaultString(input.ParticipantName, utils.DefaultString(utils.UserName(user), map[bool]string{true: "Interviewer", false: "Participant"}[role == "interviewer"]))
	result := map[string]any{
		"authorized": true, "token": "token_" + utils.RandomID(16), "sessionId": session.SessionID,
		"title": session.Title, "role": role, "participantName": name,
		"participantEmail": "", "participantPicture": "",
	}
	if user != nil {
		result["participantEmail"], result["participantPicture"] = user.Email, user.Picture
	}
	a.mu.Unlock()
	utils.WriteJSON(w, http.StatusOK, result)
}
