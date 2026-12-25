package model

import "time"

type OutboxModel struct {
	ID           uint   `gorm:"primaryKey;autoIncrement"`
	EventID      string `gorm:"index;not null"`
	EventType    string `gorm:"not null"`
	Payload      string `gorm:"type:text;not null"`
	Published    bool   `gorm:"not null;default:false"`
	Processing   bool   `gorm:"not null;default:false"`
	ProcessingAt *time.Time
	CreatedAt    time.Time
	PublishedAt  *time.Time
}

func (OutboxModel) TableName() string {
	return "outbox_events"
}
