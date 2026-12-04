package types

import "time"

type StoreMemory struct {
	ID                   uint       `gorm:"primaryKey" json:"id"`
	ShopID               uint       `gorm:"index" json:"shop_id"`
	Shop                 Shop       `gorm:"foreignKey:ShopID" json:"-"`
	Type                 string     `gorm:"index" json:"type"`
	Key                  string     `gorm:"index" json:"key"`
	Value                string     `gorm:"type:text" json:"value"`
	SourceConversationID *uint      `json:"source_conversation_id"`
	SourceMessageID      *uint      `json:"source_message_id"`
	SourceExcerpt        string     `gorm:"type:text" json:"source_excerpt"`
	Status               string     `gorm:"index" json:"status"`
	Version              uint       `json:"version"`
	ExpiresAt            *time.Time `json:"expires_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}
type StoreMemoryInput struct {
	Type      string     `json:"type"`
	Key       string     `json:"key"`
	Value     string     `json:"value"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at"`
}
type StoreMemoryPatch struct {
	Version   uint       `json:"version"`
	Value     *string    `json:"value"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at"`
}
