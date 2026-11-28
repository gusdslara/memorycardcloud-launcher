package models

import "time"

// Status of a game request ("pedido de jogo", handlers/game_requests.go).
const (
	GameRequestOpen      = "open"      // waiting: the hunter bot will look for it
	GameRequestSearching = "searching" // the hunter bot is looking right now
	GameRequestFound     = "found"     // the bot found candidates: the superadmin reviews them
	GameRequestNotFound  = "not_found" // nothing with a real build yet: the bot looks again later
	GameRequestDone      = "done"      // in the catalog (PortID)
	GameRequestRejected  = "rejected"  // not a port we can list (official PC version, piracy, typo…)
)

// GameRequest: a player asks for a port of a game, optionally for one system ("Dark Souls 2 no
// Android"). Same game + system = one request with votes. The hunter bot searches GitHub for the
// most wanted ones by itself and the superadmin follows it from the admin page.
type GameRequest struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	RequestKey string `gorm:"size:200;not null;uniqueIndex" json:"-"` // normalized game + "|" + platform
	Game       string `gorm:"size:120;not null" json:"game"`
	Platform   string `gorm:"size:16" json:"platform"` // android | ios | windows | linux | macos | "" (any)
	Console    string `gorm:"size:60" json:"console"`  // console of origin, optional
	Note       string `gorm:"size:500" json:"note"`    // first requester's note (links stripped)

	Votes  int    `gorm:"not null;default:1;index" json:"votes"`
	Status string `gorm:"size:16;not null;default:open;index" json:"status"`
	PortID string `gorm:"size:80" json:"portId,omitempty"` // catalog/community port that answers it
	Reply  string `gorm:"size:300" json:"reply,omitempty"` // superadmin's public answer

	// Hunter bookkeeping
	HuntedAt   *time.Time `json:"huntedAt,omitempty"`
	HuntCount  int        `json:"huntCount"`
	Candidates int        `json:"candidates"` // candidates the last hunt left for this game

	UserID    *uint     `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// GameRequestVote: one vote per account or address (hashed) per request.
type GameRequestVote struct {
	ID        uint   `gorm:"primaryKey"`
	RequestID uint   `gorm:"not null;uniqueIndex:idx_grv_voter"`
	Voter     string `gorm:"size:64;not null;uniqueIndex:idx_grv_voter"` // "u:<id>" or "ip:<hash>"
	CreatedAt time.Time
}
