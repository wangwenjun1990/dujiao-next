package contract

import (
	"time"

	"github.com/dujiao-next/internal/modules/gptcard/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type CardInput struct {
	Name             string
	Number           string
	ExpMonth         string
	ExpYear          string
	CVC              string
	MaxUses          int
	Enabled          bool
	SortOrder        int
	MaxUsesSet       bool
	EnabledSet       bool
	SupportedRegions []string
}

type CardView struct {
	ID                  uint         `json:"id"`
	Name                string       `json:"name"`
	Masked              string       `json:"masked"`
	ExpMonth            string       `json:"exp_month,omitempty"`
	ExpYear             string       `json:"exp_year,omitempty"`
	MaxUses             int          `json:"max_uses"`
	UsedCount           int          `json:"used_count"`
	Balance             money.Amount `json:"balance_usdt"`
	ReservedBalance     money.Amount `json:"reserved_balance_usdt"`
	AvailableBalance    money.Amount `json:"available_balance_usdt"`
	ConsecutiveFailures int          `json:"consecutive_failures"`
	Enabled             bool         `json:"enabled"`
	DisabledReason      string       `json:"disabled_reason,omitempty"`
	CredentialsLocked   bool         `json:"credentials_locked"`
	SupportedRegions    []string     `json:"supported_regions"`
	SortOrder           int          `json:"sort_order"`
}

type PendingReservationView struct {
	ProcurementOrderID uint         `json:"procurement_order_id"`
	CardID             uint         `json:"card_id"`
	Amount             money.Amount `json:"reserved_amount_usdt"`
	ExpectedCharge     money.Amount `json:"expected_charge_usdt"`
	Status             string       `json:"status"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

type Repository interface {
	GetExchangeRate() (domain.ExchangeRate, error)
	SetExchangeRate(rate decimal.Decimal, reserve *decimal.Decimal) error
	List() ([]domain.Card, error)
	Get(id uint) (*domain.Card, error)
	SetBalance(id uint, balance money.Amount) error
	ReserveForOrder(procurementOrderID uint, amount, expectedCharge money.Amount, region string) (*domain.Card, string, error)
	BeginReservation(procurementOrderID uint) (bool, error)
	AcceptReservation(orderID uint) error
	CanRetryReservation(orderID uint) (bool, error)
	ReleaseOrderReservation(procurementOrderID uint) error
	DisableAndReleaseOrderReservation(procurementOrderID uint, reason string) error
	SettleOrderReservation(procurementOrderID uint, actualAmount money.Amount) error
	ListPendingReservations() ([]domain.Reservation, error)
	ReconcileOrderReservation(procurementOrderID uint, charged bool, actualAmount money.Amount) error
	Create(*domain.Card) error
	Update(id uint, values map[string]any) error
	Delete(id uint) error
}

type Service interface {
	GetExchangeRate() (domain.ExchangeRate, error)
	SetExchangeRate(rate decimal.Decimal, reserve *decimal.Decimal) error
	SetBalance(id uint, balance money.Amount) error
	ReserveForOrder(procurementOrderID uint, amount, expectedCharge money.Amount, region string) (*domain.Card, string, error)
	BeginReservation(procurementOrderID uint) (bool, error)
	AcceptReservation(orderID uint) error
	CanRetryReservation(orderID uint) (bool, error)
	ReleaseOrderReservation(procurementOrderID uint) error
	DisableAndReleaseOrderReservation(procurementOrderID uint, reason string) error
	SettleOrderReservation(procurementOrderID uint, actualAmount money.Amount) error
	ListPendingReservations() ([]PendingReservationView, error)
	ReconcileOrderReservation(procurementOrderID uint, charged bool, actualAmount money.Amount) error
	Decrypt(card *domain.Card) (number, month, year, cvc string, err error)
}
