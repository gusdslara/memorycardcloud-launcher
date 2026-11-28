package models

import "time"

// Where a "new game" entry came from.
const (
	NewsSourceHunter     = "hunter"     // published from the hunter bot (by the superadmin or automatically)
	NewsSourceSubmission = "submission" // a player's community port approved by the superadmin
	NewsSourceCatalog    = "catalog"    // a new port in the official catalog (catalog.json of a deploy)
)

// CatalogNews is one game/port that just arrived. The app lists the unseen ones in the
// "Novidades" modal and turns them into a notification; the superadmin hides or edits them
// in /admin → "Novidades". One row per port id (a port published again updates its row).
type CatalogNews struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	PortID   string `gorm:"size:80;not null;uniqueIndex" json:"portId"`
	Name     string `gorm:"size:160" json:"name"`
	Game     string `gorm:"size:160" json:"game"`
	Console  string `gorm:"size:60" json:"console"`
	PortType string `gorm:"size:20" json:"portType"`
	Repo     string `gorm:"size:160" json:"repo"`
	// Platforms with a binary, comma separated ("android,windows").
	Platforms string `gorm:"size:60" json:"-"`
	// JSON platform → size in bytes of the port's download (0/absent when unknown).
	PortSizes string `gorm:"type:text" json:"-"`
	CoverURL  string `gorm:"size:500" json:"coverUrl"`
	Source    string `gorm:"size:16;index" json:"source"`
	Stars     int    `json:"stars"`

	SubmissionID *uint `json:"submissionId,omitempty"`
	Hidden       bool  `gorm:"index" json:"hidden"`

	CreatedAt time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CatalogSeen remembers every official catalog port id the server has already announced (or
// found on its first start), so only ports added by a later deploy become news.
type CatalogSeen struct {
	PortID    string `gorm:"primaryKey;size:80"`
	CreatedAt time.Time
}

// BotSetting is a small key → JSON store for settings the superadmin edits in /admin
// (e.g. "hunter": schedule, automatic publishing, news).
type BotSetting struct {
	Key       string `gorm:"primaryKey;size:40"`
	Value     string `gorm:"type:text;not null"`
	UpdatedAt time.Time
}
