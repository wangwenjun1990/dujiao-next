package contract

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/redemption/domain"
)

var (
	ErrNotFound      = errors.New("redemption source not found")
	ErrUnavailable   = errors.New("redemption unavailable")
	ErrBusy          = errors.New("redemption operation in progress")
	ErrCredential    = errors.New("invalid redemption credential")
	ErrCheckRequired = errors.New("redemption account check required")
	ErrConflict      = errors.New("redemption submission requires original credential")
	ErrExpired       = errors.New("redemption session expired")
	ErrIneligible    = errors.New("account is not eligible for redemption")
	ErrUnsupported   = errors.New("redemption credential type unsupported")
)

// Access carries only the existing storefront identity, never provider credentials.
type Access struct {
	UserID          uint
	Email, Password string
}

type Source struct {
	OrderID, ConnectionID uint
	Payload               string
	CanSubmit             bool
}

type SourceResolver func(context.Context, Access, string) (*Source, error)
type ProviderResolver func(context.Context, uint) (Provider, error)

type Plan struct {
	Name       string `json:"name"`
	Platform   string `json:"platform_code"`
	Region     string `json:"region_name"`
	RegionCode string `json:"region_code"`
}

type Account struct {
	Email  string `json:"account"`
	Plan   string `json:"plan_label"`
	Status string `json:"subscription_status_label"`
}

type Step struct {
	Index  int    `json:"index"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

type Progress struct {
	OrderNo  string `json:"order_no"`
	Status   string `json:"status"`
	Message  string `json:"message"`
	Percent  int    `json:"progress_percent"`
	Steps    []Step `json:"steps,omitempty"`
	CanRetry bool   `json:"can_retry"`
}

type Verified struct {
	ID, Token                  string
	Plan                       Plan
	CredentialURL              string
	ExpiresAt, StatusExpiresAt time.Time
}

// Provider is an optional capability of an upstream adapter. Purchase and payment
// interfaces remain unchanged; future providers implement this capability only.
// Return public display fields only. SubmitRedemption may return ErrIneligible
// only when the provider guarantees that no order or payment was created.
type Provider interface {
	RedemptionVouchers(payload string) []string
	VerifyRedemption(context.Context, string) (*Verified, error)
	CheckRedemptionAccount(context.Context, string) (*Account, error)
	SubmitRedemption(ctx context.Context, sessionID, token, idempotencyKey, credential string) (*Progress, error)
	RedemptionStatus(ctx context.Context, sessionID, token string) (*Progress, error)
}

type Store interface {
	GetOrCreate(context.Context, uint, int) (*domain.Session, error)
	Acquire(ctx context.Context, id uint, lease string, until time.Time) (bool, error)
	Save(ctx context.Context, session *domain.Session, lease string) error
	Release(ctx context.Context, id uint, lease string) error
}

type View struct {
	Index         int       `json:"index"`
	Plan          *Plan     `json:"plan,omitempty"`
	Account       *Account  `json:"account,omitempty"`
	CredentialURL string    `json:"credential_url,omitempty"`
	Stage         string    `json:"stage"`
	Progress      *Progress `json:"progress,omitempty"`
	CanSubmit     bool      `json:"can_submit"`
}
