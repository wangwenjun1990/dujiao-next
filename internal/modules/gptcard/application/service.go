package application

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/modules/gptcard/contract"
	"github.com/dujiao-next/internal/modules/gptcard/domain"
	"github.com/dujiao-next/internal/shared/gptregion"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type Service struct {
	repo contract.Repository
	key  []byte
}

func NewService(repo contract.Repository, secret string) *Service {
	return &Service{repo: repo, key: crypto.DeriveKey(secret)}
}

func (s *Service) List() ([]contract.CardView, error) {
	cards, err := s.repo.List()
	if err != nil {
		return nil, err
	}
	views := make([]contract.CardView, 0, len(cards))
	for _, card := range cards {
		views = append(views, s.view(card))
	}
	return views, nil
}

func (s *Service) EditView(id uint) (*contract.CardView, error) {
	card, err := s.repo.Get(id)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, fmt.Errorf("card not found")
	}
	view := s.view(*card)
	return &view, nil
}

func (s *Service) Create(input contract.CardInput) error {
	if strings.TrimSpace(input.Number) == "" || strings.TrimSpace(input.ExpMonth) == "" || strings.TrimSpace(input.ExpYear) == "" || strings.TrimSpace(input.CVC) == "" {
		return fmt.Errorf("card fields are required")
	}
	if input.MaxUses <= 0 {
		return fmt.Errorf("max_uses must be greater than zero")
	}
	regions := normalizeRegions(input.SupportedRegions)
	if len(regions) == 0 {
		return fmt.Errorf("supported regions are required")
	}
	if _, _, err := normalizeExpiry(input.ExpMonth, input.ExpYear); err != nil {
		return err
	}
	plain := strings.Join([]string{input.Number, input.ExpMonth, input.ExpYear, input.CVC}, "|")
	ciphertext, err := crypto.Encrypt(s.key, plain)
	if err != nil {
		return err
	}
	return s.repo.Create(&domain.Card{Name: strings.TrimSpace(input.Name), EncryptedCard: ciphertext, MaxUses: input.MaxUses, Enabled: input.Enabled, SortOrder: input.SortOrder, SupportedRegions: regions})
}

func (s *Service) Update(id uint, input contract.CardInput) error {
	values := map[string]any{"name": strings.TrimSpace(input.Name), "sort_order": input.SortOrder}
	maxUsesSet := input.MaxUsesSet || input.MaxUses > 0
	card, err := s.repo.Get(id)
	if err != nil {
		return err
	}
	if card == nil {
		return fmt.Errorf("card not found")
	}
	if !maxUsesSet {
		input.MaxUses = card.MaxUses
	}
	if input.MaxUses <= 0 {
		return fmt.Errorf("max_uses must be greater than zero")
	}
	values["max_uses"] = input.MaxUses
	if input.EnabledSet && input.Enabled && input.SupportedRegions == nil && len(card.SupportedRegions) == 0 {
		return fmt.Errorf("supported regions are required")
	}
	if input.EnabledSet {
		values["enabled"] = input.Enabled
		if input.Enabled {
			values["disabled_reason"] = ""
		}
	}
	if input.SupportedRegions != nil {
		regions := normalizeRegions(input.SupportedRegions)
		if len(regions) == 0 {
			return fmt.Errorf("supported regions are required")
		}
		values["supported_regions"] = regions
	}
	hasCardField := strings.TrimSpace(input.Number) != "" || strings.TrimSpace(input.ExpMonth) != "" || strings.TrimSpace(input.ExpYear) != "" || strings.TrimSpace(input.CVC) != ""
	if hasCardField {
		if card.UsedCount != 0 || card.ReservedCount != 0 {
			return fmt.Errorf("card credentials are locked")
		}
		if strings.TrimSpace(input.Number) == "" || strings.TrimSpace(input.ExpMonth) == "" || strings.TrimSpace(input.ExpYear) == "" || strings.TrimSpace(input.CVC) == "" {
			return fmt.Errorf("all card fields are required when replacing card credentials")
		}
		if _, _, err := normalizeExpiry(input.ExpMonth, input.ExpYear); err != nil {
			return err
		}
		plain := strings.Join([]string{input.Number, input.ExpMonth, input.ExpYear, input.CVC}, "|")
		ciphertext, err := crypto.Encrypt(s.key, plain)
		if err != nil {
			return err
		}
		values["encrypted_card"] = ciphertext
	}
	if err := s.repo.Update(id, values); err != nil {
		return err
	}
	logger.Infow("gpt_card_updated", "gpt_card_id", id, "enabled", input.Enabled, "max_uses", input.MaxUses, "sort_order", input.SortOrder, "credentials_replaced", hasCardField)
	return nil
}

func (s *Service) Delete(id uint) error                          { return s.repo.Delete(id) }
func (s *Service) GetExchangeRate() (domain.ExchangeRate, error) { return s.repo.GetExchangeRate() }
func (s *Service) SetExchangeRate(rate decimal.Decimal, reserve *decimal.Decimal) error {
	return s.repo.SetExchangeRate(rate, reserve)
}
func (s *Service) SetBalance(id uint, balance money.Amount) error {
	return s.repo.SetBalance(id, balance)
}
func (s *Service) ReserveForOrder(orderID uint, amount, expectedCharge money.Amount, region string) (*domain.Card, string, error) {
	return s.repo.ReserveForOrder(orderID, amount, expectedCharge, region)
}
func (s *Service) AcceptReservation(orderID uint) error { return s.repo.AcceptReservation(orderID) }
func (s *Service) CanRetryReservation(orderID uint) (bool, error) {
	return s.repo.CanRetryReservation(orderID)
}
func (s *Service) BeginReservation(orderID uint) (bool, error) {
	return s.repo.BeginReservation(orderID)
}
func (s *Service) ReleaseOrderReservation(orderID uint) error {
	return s.repo.ReleaseOrderReservation(orderID)
}
func (s *Service) DisableAndReleaseOrderReservation(orderID uint, reason string) error {
	return s.repo.DisableAndReleaseOrderReservation(orderID, strings.TrimSpace(reason))
}
func (s *Service) SettleOrderReservation(orderID uint, actual money.Amount) error {
	return s.repo.SettleOrderReservation(orderID, actual)
}
func (s *Service) ListPendingReservations() ([]contract.PendingReservationView, error) {
	reservations, err := s.repo.ListPendingReservations()
	if err != nil {
		return nil, err
	}
	views := make([]contract.PendingReservationView, 0, len(reservations))
	for _, reservation := range reservations {
		views = append(views, contract.PendingReservationView{ProcurementOrderID: reservation.ProcurementOrderID, CardID: reservation.CardID, Amount: reservation.Amount, ExpectedCharge: reservation.ExpectedCharge, Status: reservation.Status, UpdatedAt: reservation.UpdatedAt})
	}
	return views, nil
}
func (s *Service) ReconcileOrderReservation(orderID uint, charged bool, actual money.Amount) error {
	return s.repo.ReconcileOrderReservation(orderID, charged, actual)
}

func (s *Service) Decrypt(card *domain.Card) (number, month, year, cvc string, err error) {
	plain, err := crypto.Decrypt(s.key, card.EncryptedCard)
	if err != nil {
		return "", "", "", "", err
	}
	parts := strings.Split(plain, "|")
	if len(parts) != 4 {
		return "", "", "", "", fmt.Errorf("invalid encrypted card")
	}
	month = strings.TrimSpace(parts[1])
	year = strings.TrimSpace(parts[2])
	if _, _, err := normalizeExpiry(month, year); err != nil {
		return "", "", "", "", err
	}
	return parts[0], month, year, parts[3], nil
}

func normalizeExpiry(month, year string) (string, string, error) {
	month = strings.TrimSpace(month)
	year = strings.TrimSpace(year)
	monthNumber, err := strconv.Atoi(month)
	if err != nil || monthNumber < 1 || monthNumber > 12 {
		return "", "", fmt.Errorf("invalid card expiry month")
	}
	if len(year) != 2 && len(year) != 4 {
		return "", "", fmt.Errorf("invalid card expiry year")
	}
	yearNumber, err := strconv.Atoi(year)
	if err != nil {
		return "", "", fmt.Errorf("invalid card expiry year")
	}
	if len(year) == 2 {
		yearNumber += 2000
	}
	return fmt.Sprintf("%02d", monthNumber), fmt.Sprintf("%04d", yearNumber), nil
}

func (s *Service) view(card domain.Card) contract.CardView {
	masked := ""
	expMonth, expYear := "", ""
	if number, month, year, _, err := s.Decrypt(&card); err == nil {
		expMonth, expYear = month, year
		if len(number) >= 4 {
			masked = "**** **** **** " + number[len(number)-4:]
		}
	}
	available := card.Balance.Decimal.Sub(card.ReservedBalance.Decimal)
	return contract.CardView{ID: card.ID, Name: card.Name, Masked: masked, ExpMonth: expMonth, ExpYear: expYear, MaxUses: card.MaxUses, UsedCount: card.UsedCount, Balance: card.Balance, ReservedBalance: card.ReservedBalance, AvailableBalance: money.FromDecimal(available), ConsecutiveFailures: card.ConsecutiveFailures, Enabled: card.Enabled, DisabledReason: card.DisabledReason, CredentialsLocked: card.UsedCount > 0 || card.ReservedCount > 0, SupportedRegions: append([]string{}, card.SupportedRegions...), SortOrder: card.SortOrder}
}

func normalizeRegions(regions []string) jsonslice.Strings {
	seen := make(map[string]struct{}, len(regions))
	result := make([]string, 0, len(regions))
	for _, raw := range regions {
		region := strings.ToUpper(strings.TrimSpace(raw))
		if gptregion.Currency(region) == "" {
			return nil
		}
		if _, ok := seen[region]; ok {
			continue
		}
		seen[region] = struct{}{}
		result = append(result, region)
	}
	return result
}
