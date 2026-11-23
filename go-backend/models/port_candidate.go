package models

import "time"

// Status of a port found by the hunter bot (handlers/port_hunter.go).
const (
	PortCandidateNew       = "new"       // waiting for the superadmin
	PortCandidateSent      = "sent"      // turned into a community port submission (pending or approved)
	PortCandidateDismissed = "dismissed" // not a port / not wanted: the bot never brings it back
)

// PortCandidate is a GitHub repository the hunter bot found that looks like a port/recomp/decomp
// with a downloadable release and is not in the catalog yet. The superadmin sends it to the
// community ports (PortSubmission) or dismisses it.
type PortCandidate struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	RepoKey  string `gorm:"size:160;not null;uniqueIndex" json:"-"` // owner/repo, lower case
	Repo     string `gorm:"size:160;not null" json:"repo"`          // owner/repo as GitHub spells it
	Game     string `gorm:"size:160" json:"game"`                   // best guess of the game's title (editable)
	Console  string `gorm:"size:60;index" json:"console"`           // console of origin (same names as PortSubmission)
	PortType string `gorm:"size:20" json:"portType"`

	Description string     `gorm:"size:500" json:"description"`
	Stars       int        `gorm:"index" json:"stars"`
	PushedAt    *time.Time `json:"pushedAt"`

	// Platforms with a binary in the newest release, comma separated ("android,windows").
	Platforms  string     `gorm:"size:60;index" json:"platforms"`
	Assets     string     `gorm:"type:text" json:"-"` // JSON: platform → {name,url,size}
	ReleaseTag string     `gorm:"size:120" json:"releaseTag"`
	ReleaseAt  *time.Time `json:"releaseAt"`

	Query        string `gorm:"size:200" json:"query"` // search that found it first
	Status       string `gorm:"size:16;not null;default:new;index" json:"status"`
	SubmissionID *uint  `json:"submissionId"`

	CheckedAt time.Time `json:"checkedAt"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"-"`
}
