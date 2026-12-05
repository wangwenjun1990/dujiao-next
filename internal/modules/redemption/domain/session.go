package domain

import "time"

// Session stores recovery information. Raw customer credentials are never stored.
type Session struct {
	ID              uint `gorm:"primarykey"`
	OrderID         uint `gorm:"uniqueIndex:idx_redemption_order_voucher;not null"`
	VoucherIndex    int  `gorm:"uniqueIndex:idx_redemption_order_voucher;not null"`
	ConnectionID    uint
	VoucherHash     string `gorm:"size:64"`
	RemoteID        string `gorm:"size:128"`
	TokenCipher     string `gorm:"type:text"`
	SubmitKey       string `gorm:"size:64"`
	CredentialHash  string `gorm:"size:64"`
	Submitted       bool
	ViewJSON        string `gorm:"type:text"`
	ExpiresAt       time.Time
	StatusExpiresAt time.Time
	LeaseToken      string `gorm:"size:64"`
	LeaseUntil      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (Session) TableName() string { return "redemption_sessions" }
