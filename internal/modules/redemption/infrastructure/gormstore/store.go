package gormstore

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/redemption/contract"
	"github.com/dujiao-next/internal/modules/redemption/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) GetOrCreate(ctx context.Context, orderID uint, index int) (*domain.Session, error) {
	var existing domain.Session
	err := s.db.WithContext(ctx).Where("order_id = ? AND voucher_index = ?", orderID, index).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	row := domain.Session{OrderID: orderID, VoucherIndex: index}
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return nil, err
	}
	err = s.db.WithContext(ctx).Where("order_id = ? AND voucher_index = ?", orderID, index).First(&row).Error
	return &row, err
}

func (s *Store) Acquire(ctx context.Context, id uint, lease string, until time.Time) (bool, error) {
	r := s.db.WithContext(ctx).Model(&domain.Session{}).Where("id = ? AND (lease_until IS NULL OR lease_until < ?)", id, time.Now().UTC()).Updates(map[string]any{"lease_token": lease, "lease_until": until})
	return r.RowsAffected == 1, r.Error
}

func (s *Store) Save(ctx context.Context, row *domain.Session, lease string) error {
	values := map[string]any{
		"connection_id": row.ConnectionID, "voucher_hash": row.VoucherHash, "remote_id": row.RemoteID,
		"token_cipher": row.TokenCipher, "submit_key": row.SubmitKey, "credential_hash": row.CredentialHash,
		"submitted": row.Submitted, "view_json": row.ViewJSON, "expires_at": row.ExpiresAt, "status_expires_at": row.StatusExpiresAt,
	}
	r := s.db.WithContext(ctx).Model(&domain.Session{}).Where("id = ? AND lease_token = ?", row.ID, lease).Updates(values)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return contract.ErrBusy
	}
	return nil
}

func (s *Store) Release(ctx context.Context, id uint, lease string) error {
	return s.db.WithContext(ctx).Model(&domain.Session{}).Where("id = ? AND lease_token = ?", id, lease).Updates(map[string]any{"lease_token": "", "lease_until": nil}).Error
}
