package gormstore

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dujiao-next/internal/modules/gptcard/contract"
	"github.com/dujiao-next/internal/modules/gptcard/domain"
	"github.com/dujiao-next/internal/shared/gptregion"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Store struct {
	db                 *gorm.DB
	unconfirmedCharges func(*gorm.DB) *gorm.DB
}

func New(db *gorm.DB) *Store { return &Store{db: db} }

// WithUnconfirmedCharges 绑定采购查询，在同一事务内确认对账资格和实际扣款。
func (s *Store) WithUnconfirmedCharges(scope func(*gorm.DB) *gorm.DB) *Store {
	s.unconfirmedCharges = scope
	return s
}

func (s *Store) GetExchangeRate() (domain.ExchangeRate, error) {
	var setting domain.ExchangeRate
	err := s.db.First(&setting, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ExchangeRate{ID: 1, SafetyReserve: decimal.NewFromInt(5)}, nil
	}
	return setting, err
}

func (s *Store) SetExchangeRate(rate decimal.Decimal, reserve *decimal.Decimal) error {
	if !rate.IsPositive() || (reserve != nil && reserve.IsNegative()) {
		return fmt.Errorf("invalid rate or reserve")
	}
	setting, err := s.GetExchangeRate()
	if err != nil {
		return err
	}
	values := map[string]any{"id": 1, "cny_per_usdt": rate}
	if reserve != nil {
		setting.SafetyReserve = reserve.Round(2)
	}
	values["safety_reserve"] = setting.SafetyReserve
	return s.db.Model(&domain.ExchangeRate{}).Where("id = ?", 1).Assign(values).FirstOrCreate(&domain.ExchangeRate{}).Error
}

func (s *Store) List() ([]domain.Card, error) {
	var cards []domain.Card
	err := s.db.Where("deleted_at IS NULL").Order("sort_order ASC, id ASC").Find(&cards).Error
	return cards, err
}

func (s *Store) Get(id uint) (*domain.Card, error) {
	var card domain.Card
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &card, nil
}

func (s *Store) SetBalance(id uint, balance money.Amount) error {
	if balance.IsNegative() {
		return fmt.Errorf("balance must not be negative")
	}
	result := s.db.Model(&domain.Card{}).Where("id = ? AND deleted_at IS NULL AND reserved_balance_usdt <= ?", id, balance).Update("balance_usdt", balance)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("card not found or balance is below reserved amount")
	}
	return nil
}

func (s *Store) ReserveForOrder(orderID uint, amount, expectedCharge money.Amount, region string) (*domain.Card, string, error) {
	region = strings.ToUpper(strings.TrimSpace(region))
	if gptregion.Currency(region) == "" || orderID == 0 || amount.LessThanOrEqual(decimal.Zero) || expectedCharge.LessThanOrEqual(decimal.Zero) || amount.LessThan(expectedCharge.Decimal) {
		return nil, "", fmt.Errorf("procurement order and positive reservation amount are required")
	}
	var selected *domain.Card
	var status string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var reservation domain.Reservation
		err := tx.Where("procurement_order_id = ?", orderID).First(&reservation).Error
		if err == nil && reservation.Status != "released" {
			status = reservation.Status
			if status == "reserved" {
				status = "already_reserved"
			}
			return tx.Where("id = ? AND deleted_at IS NULL", reservation.CardID).First(&selected).Error
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		var cards []domain.Card
		// JSON 数组只存规范化后的地区代码。SQLite、PostgreSQL 均可按完整字符串匹配。
		regionMatch := `%"` + region + `"%`
		query := tx.Where("CAST(supported_regions AS TEXT) LIKE ?", regionMatch).Where("deleted_at IS NULL AND enabled = ? AND used_count + reserved_count < max_uses AND balance_usdt >= ROUND(reserved_balance_usdt + ?, 2)", true, amount)
		if err := query.Order("id ASC").Find(&cards).Error; err != nil {
			return err
		}
		var cursor domain.RotationCursor
		cursorErr := tx.Where("region_code = ?", region).First(&cursor).Error
		if cursorErr != nil && !errors.Is(cursorErr, gorm.ErrRecordNotFound) {
			return cursorErr
		}
		ordered := make([]domain.Card, 0, len(cards))
		for i := range cards {
			if cursor.LastCardID == 0 || cards[i].ID > cursor.LastCardID {
				ordered = append(ordered, cards[i])
			}
		}
		for i := range cards {
			if cursor.LastCardID != 0 && cards[i].ID <= cursor.LastCardID {
				ordered = append(ordered, cards[i])
			}
		}
		for i := range ordered {
			card := &ordered[i]
			updated := tx.Model(&domain.Card{}).Where("CAST(supported_regions AS TEXT) LIKE ?", regionMatch).
				Where("id = ? AND deleted_at IS NULL AND enabled = ? AND used_count + reserved_count < max_uses AND balance_usdt >= ROUND(reserved_balance_usdt + ?, 2)", card.ID, true, amount).
				Updates(map[string]any{"reserved_count": gorm.Expr("reserved_count + 1"), "reserved_balance_usdt": gorm.Expr("ROUND(reserved_balance_usdt + ?, 2)", amount)})
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				continue
			}
			cursor.RegionCode = region
			cursor.LastCardID = card.ID
			if saveErr := tx.Save(&cursor).Error; saveErr != nil {
				return saveErr
			}
			if errors.Is(err, gorm.ErrRecordNotFound) {
				reservation = domain.Reservation{ProcurementOrderID: orderID}
			}
			reservation.CardID = card.ID
			reservation.Amount = amount
			reservation.ExpectedCharge = expectedCharge
			reservation.Status = "reserved"
			if reservation.ID == 0 {
				if createErr := tx.Create(&reservation).Error; createErr != nil {
					return createErr
				}
			} else {
				reused := tx.Model(&reservation).Where("status = ?", "released").Updates(map[string]any{"card_id": card.ID, "amount": amount, "expected_charge": expectedCharge, "status": "reserved"})
				if reused.Error != nil {
					return reused.Error
				}
				if reused.RowsAffected != 1 {
					return fmt.Errorf("reservation already claimed")
				}
			}
			card.ReservedCount++
			card.ReservedBalance = money.FromDecimal(card.ReservedBalance.Add(amount.Decimal))
			selected = card
			status = "reserved"
			return nil
		}
		status = "unavailable"
		return nil
	})
	return selected, status, err
}

func (s *Store) BeginReservation(orderID uint) (bool, error) {
	result := s.db.Model(&domain.Reservation{}).Where("procurement_order_id = ? AND status = ?", orderID, "reserved").Update("status", "in_flight")
	return result.RowsAffected == 1, result.Error
}

func (s *Store) AcceptReservation(orderID uint) error {
	return s.db.Model(&domain.Reservation{}).Where("procurement_order_id = ? AND status = ?", orderID, "in_flight").Update("status", "accepted").Error
}

func (s *Store) CanRetryReservation(orderID uint) (bool, error) {
	var count int64
	err := s.db.Model(&domain.Reservation{}).Where("procurement_order_id = ? AND status <> ?", orderID, "released").Count(&count).Error
	return count == 0, err
}

func (s *Store) ReleaseOrderReservation(orderID uint) error {
	return s.releaseOrderReservation(orderID, false, "")
}

func (s *Store) DisableAndReleaseOrderReservation(orderID uint, reason string) error {
	return s.releaseOrderReservation(orderID, true, reason)
}

func (s *Store) releaseOrderReservation(orderID uint, cardFailure bool, reason string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var reservation domain.Reservation
		if err := tx.Where("procurement_order_id = ?", orderID).First(&reservation).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		allowed := []string{"reserved"}
		if !cardFailure {
			allowed = append(allowed, "in_flight", "accepted")
		}
		if cardFailure {
			if reservation.Status == "consumed" {
				return fmt.Errorf("reservation already settled")
			}
		}
		result := tx.Model(&domain.Reservation{}).Where("id = ? AND status IN ?", reservation.ID, allowed).Update("status", "released")
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		updates := map[string]any{"reserved_count": gorm.Expr("reserved_count - 1"), "reserved_balance_usdt": gorm.Expr("ROUND(reserved_balance_usdt - ?, 2)", reservation.Amount)}
		if cardFailure {
			updates["consecutive_failures"] = gorm.Expr("consecutive_failures + 1")
			updates["enabled"] = false
			if strings.TrimSpace(reason) != "" {
				updates["disabled_reason"] = strings.TrimSpace(reason)
			}
		} else {
			updates["consecutive_failures"] = 0
		}
		result = tx.Model(&domain.Card{}).Where("id = ? AND reserved_count > 0", reservation.CardID).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("no matching card reservation")
		}
		return nil
	})
}

func (s *Store) SettleOrderReservation(orderID uint, actualAmount money.Amount) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var reservation domain.Reservation
		if err := tx.Where("procurement_order_id = ?", orderID).First(&reservation).Error; err != nil {
			return err
		}
		if reservation.Status == "consumed" {
			return nil
		}
		if actualAmount.LessThanOrEqual(decimal.Zero) {
			actualAmount = reservation.ExpectedCharge
		}
		return settleReservation(tx, reservation, actualAmount, []string{"reserved", "in_flight", "accepted"})
	})
}

// 结算时只释放本单预占，其余预占仍由余额覆盖。SQLite 金额运算显式舍入到分。
func settleReservation(tx *gorm.DB, reservation domain.Reservation, actualAmount money.Amount, allowed []string) error {
	result := tx.Model(&domain.Card{}).Where("id = ? AND reserved_count > 0 AND reserved_balance_usdt >= ? AND balance_usdt >= ROUND(reserved_balance_usdt - ? + ?, 2)", reservation.CardID, reservation.Amount, reservation.Amount, actualAmount).Updates(map[string]any{
		"reserved_count":        gorm.Expr("reserved_count - 1"),
		"reserved_balance_usdt": gorm.Expr("ROUND(reserved_balance_usdt - ?, 2)", reservation.Amount),
		"balance_usdt":          gorm.Expr("ROUND(balance_usdt - ?, 2)", actualAmount),
		"used_count":            gorm.Expr("used_count + 1"),
		"consecutive_failures":  0,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("card %d has insufficient balance or no matching reservation count", reservation.CardID)
	}
	result = tx.Model(&domain.Reservation{}).Where("id = ? AND status IN ?", reservation.ID, allowed).Update("status", "consumed")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("reservation %d is no longer active", reservation.ID)
	}
	return nil
}

func (s *Store) ListPendingReservations() ([]domain.Reservation, error) {
	var reservations []domain.Reservation
	if s.unconfirmedCharges == nil {
		return nil, fmt.Errorf("procurement reconciliation is not configured")
	}
	orders := s.unconfirmedCharges(s.db).Select("id")
	err := s.db.Where("status = ? AND procurement_order_id IN (?)", "in_flight", orders).
		Order("updated_at ASC, id ASC").Find(&reservations).Error
	return reservations, err
}

func (s *Store) ReconcileOrderReservation(orderID uint, charged bool, actualAmount money.Amount) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var reservation domain.Reservation
		if err := tx.Where("procurement_order_id = ? AND status = ?", orderID, "in_flight").First(&reservation).Error; err != nil {
			return err
		}
		if s.unconfirmedCharges == nil {
			return fmt.Errorf("procurement reconciliation is not configured")
		}
		if !charged {
			actualAmount = money.FromDecimal(decimal.Zero)
		} else if actualAmount.LessThanOrEqual(decimal.Zero) {
			return fmt.Errorf("actual charge must be positive when confirming a charge")
		}
		recorded := s.unconfirmedCharges(tx).Where("id = ? AND gpt_card_id = ?", orderID, reservation.CardID).
			Updates(map[string]any{"gpt_charge_usdt": actualAmount, "gpt_charge_estimated": false})
		if recorded.Error != nil {
			return recorded.Error
		}
		if recorded.RowsAffected != 1 {
			return fmt.Errorf("procurement order is not awaiting reconciliation")
		}
		if charged {
			return settleReservation(tx, reservation, actualAmount, []string{"in_flight"})
		}
		result := tx.Model(&domain.Card{}).Where("id = ? AND reserved_count > 0", reservation.CardID).Updates(map[string]any{
			"reserved_count": gorm.Expr("reserved_count - 1"), "reserved_balance_usdt": gorm.Expr("ROUND(reserved_balance_usdt - ?, 2)", reservation.Amount),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("card %d has no matching reservation count", reservation.CardID)
		}
		result = tx.Model(&domain.Reservation{}).Where("id = ? AND status = ?", reservation.ID, "in_flight").Update("status", "released")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("reservation %d is no longer in flight", reservation.ID)
		}
		return nil
	})
}

func (s *Store) Create(card *domain.Card) error { return s.db.Create(card).Error }

func (s *Store) Update(id uint, values map[string]any) error {
	query := s.db.Model(&domain.Card{}).Where("id = ? AND deleted_at IS NULL", id)
	if _, replacing := values["encrypted_card"]; replacing {
		query = query.Where("used_count = 0 AND reserved_count = 0")
	}
	result := query.Updates(values)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("card unavailable or credentials locked")
	}
	return nil
}

func (s *Store) Delete(id uint) error {
	result := s.db.Model(&domain.Card{}).Where("id = ? AND reserved_count = 0 AND deleted_at IS NULL", id).Update("deleted_at", gorm.Expr("CURRENT_TIMESTAMP"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("card missing or reserved")
	}
	return nil
}

var _ contract.Repository = (*Store)(nil)
