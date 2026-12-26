package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// Card stores a merchant-owned payment card used by GPT API subscriptions.
// Sensitive fields are encrypted at rest and never exposed by API presenters.
type Card struct {
	ID                  uint              `gorm:"primarykey" json:"id"`
	Name                string            `gorm:"type:varchar(100);not null" json:"name"`
	EncryptedCard       string            `gorm:"type:text;not null" json:"-"`
	MaxUses             int               `gorm:"not null;default:1" json:"max_uses"`
	UsedCount           int               `gorm:"not null;default:0" json:"used_count"`
	ReservedCount       int               `gorm:"not null;default:0" json:"reserved_count"`
	Balance             money.Amount      `gorm:"column:balance_usdt;type:decimal(20,2);not null;default:0" json:"balance_usdt"`
	ReservedBalance     money.Amount      `gorm:"column:reserved_balance_usdt;type:decimal(20,2);not null;default:0" json:"reserved_balance_usdt"`
	ConsecutiveFailures int               `gorm:"not null;default:0" json:"consecutive_failures"`
	Enabled             bool              `gorm:"not null;default:false;index" json:"enabled"`
	DisabledReason      string            `gorm:"type:text" json:"disabled_reason,omitempty"`
	SupportedRegions    jsonslice.Strings `gorm:"type:json" json:"supported_regions"`
	SortOrder           int               `gorm:"not null;default:0;index" json:"sort_order"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
	DeletedAt           *time.Time        `gorm:"index" json:"-"`
}

func (Card) TableName() string { return "gpt_cards" }

// Reservation is the durable, idempotency-keyed balance hold for a procurement order.
type Reservation struct {
	ID                 uint         `gorm:"primarykey" json:"id"`
	ProcurementOrderID uint         `gorm:"uniqueIndex;not null" json:"procurement_order_id"`
	CardID             uint         `gorm:"index;not null" json:"card_id"`
	Amount             money.Amount `gorm:"type:decimal(20,2);not null" json:"amount_usdt"`
	ExpectedCharge     money.Amount `gorm:"type:decimal(20,2);not null" json:"expected_charge_usdt"`
	Status             string       `gorm:"type:varchar(16);index;not null" json:"status"`
	CreatedAt          time.Time    `json:"created_at"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

func (Reservation) TableName() string { return "gpt_card_reservations" }

type ExchangeRate struct {
	ID            uint            `gorm:"primarykey" json:"id"`
	SafetyReserve decimal.Decimal `gorm:"type:decimal(20,2);not null;default:5" json:"safety_reserve_usdt"`
	CNYPerUSDT    decimal.Decimal `gorm:"type:decimal(20,8);not null;default:0" json:"cny_per_usdt"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (ExchangeRate) TableName() string { return "gpt_card_exchange_rate" }

// RotationCursor stores the last card selected for one GPT region.
type RotationCursor struct {
	RegionCode string    `gorm:"column:region_code;primaryKey;type:varchar(8)"`
	LastCardID uint      `gorm:"not null;default:0"`
	UpdatedAt  time.Time `gorm:"index"`
}

func (RotationCursor) TableName() string { return "gpt_card_rotation_cursors" }
