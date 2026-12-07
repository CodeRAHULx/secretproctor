package domain

type User struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

type SessionPayload struct {
	SessionID       string `json:"sessionId"`
	Title           string `json:"title"`
	Passcode        string `json:"passcode"`
	CandidateName   string `json:"candidateName"`
	Role            string `json:"role"`
	ParticipantName string `json:"participantName"`
	CreatorUserID   string `json:"creatorUserId"`
}
