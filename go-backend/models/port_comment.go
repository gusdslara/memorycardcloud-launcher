package models

import "time"

// PortComment is a message in the open discussion of a catalog port ("Comentários").
// Anyone may write: signed-in users with their account name, visitors with a nickname.
// One level of replies (ParentID). Removed by the author (accounts only) or the superadmin.
type PortComment struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	PortID   string `gorm:"size:80;not null;index" json:"portId"`
	ParentID *uint  `gorm:"index" json:"parentId"`
	// UserID is the author's account (nil for visitors). Never exposed.
	UserID *uint  `gorm:"index" json:"-"`
	Author string `gorm:"size:40;not null" json:"author"`
	Guest  bool   `gorm:"not null;default:false" json:"guest"`
	Admin  bool   `gorm:"not null;default:false" json:"admin"` // written by the superadmin
	Body   string `gorm:"size:1500;not null" json:"body"`
	// Optional context: where the author plays ("android" + "Snapdragon 8 Gen 2").
	Platform string `gorm:"size:16" json:"platform"`
	Hardware string `gorm:"size:120" json:"hardware"`
	// IPHash: salted hash of the address, for rate limiting and moderation. Never exposed.
	IPHash    string    `gorm:"size:32;index" json:"-"`
	CreatedAt time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt time.Time `json:"-"`
}
