package gormstore_test

import (
	"testing"

	gptcarddomain "github.com/dujiao-next/internal/modules/gptcard/domain"
	gptcardgormstore "github.com/dujiao-next/internal/modules/gptcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestStoreReservesAndConsumesAvailableCardsFairly(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}, &gptcarddomain.Reservation{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := gptcardgormstore.New(db)
	cards := []gptcarddomain.Card{{Name: "first", EncryptedCard: "encrypted", MaxUses: 2, Balance: money.FromDecimal(decimal.NewFromInt(20)), SupportedRegions: []string{"US"}, Enabled: true}, {Name: "second", EncryptedCard: "encrypted", MaxUses: 2, Balance: money.FromDecimal(decimal.NewFromInt(20)), SupportedRegions: []string{"US"}, Enabled: true}}
	for i := range cards {
		if err := store.Create(&cards[i]); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	first, status, err := store.ReserveForOrder(101, money.FromDecimal(decimal.NewFromInt(15)), money.FromDecimal(decimal.NewFromInt(10)), "US")
	if err != nil || first == nil || status != "reserved" {
		t.Fatalf("reserve first: card=%v err=%v", first, err)
	}
	started, err := store.BeginReservation(101)
	if err != nil || !started {
		t.Fatalf("begin reservation: started=%v err=%v", started, err)
	}
	if err := store.SettleOrderReservation(101, money.FromDecimal(decimal.NewFromInt(10))); err != nil {
		t.Fatalf("settle reservation: %v", err)
	}
	firstAfter, err := store.Get(first.ID)
	if err != nil || firstAfter.UsedCount != 1 || firstAfter.ReservedCount != 0 || firstAfter.Balance.String() != "10.00" {
		t.Fatalf("unexpected first card counts %+v err=%v", firstAfter, err)
	}
}

func TestStoreDisableAndUpdatePreserveEnabledState(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := gptcardgormstore.New(db)
	card := gptcarddomain.Card{Name: "test", EncryptedCard: "encrypted", MaxUses: 3, SupportedRegions: []string{"US"}, Enabled: true}
	if err := store.Create(&card); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.Update(card.ID, map[string]any{"name": "edited"}); err != nil {
		t.Fatalf("edit without enabled: %v", err)
	}
	updated, err := store.Get(card.ID)
	if err != nil || !updated.Enabled {
		t.Fatalf("editing fields changed enabled state: %+v err=%v", updated, err)
	}
	if err := store.Update(card.ID, map[string]any{"enabled": false}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	updated, err = store.Get(card.ID)
	if err != nil || updated.Enabled {
		t.Fatalf("disable did not persist: %+v err=%v", updated, err)
	}
}

func TestStoreBalanceReservationAndConsecutiveFailures(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}, &gptcarddomain.Reservation{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := gptcardgormstore.New(db)
	card := gptcarddomain.Card{Name: "funded", EncryptedCard: "encrypted", MaxUses: 2, Balance: money.FromDecimal(decimal.NewFromInt(25)), SupportedRegions: []string{"US"}, Enabled: true}
	if err := store.Create(&card); err != nil {
		t.Fatal(err)
	}
	amount := money.FromDecimal(decimal.NewFromInt(15))
	if _, status, err := store.ReserveForOrder(201, amount, money.FromDecimal(decimal.NewFromInt(10)), "US"); err != nil || status != "reserved" {
		t.Fatalf("first reserve status=%s err=%v", status, err)
	}
	if _, status, err := store.ReserveForOrder(202, amount, money.FromDecimal(decimal.NewFromInt(10)), "US"); err != nil || status != "unavailable" {
		t.Fatalf("overcommit reserve status=%s err=%v", status, err)
	}
	if err := store.SetBalance(card.ID, money.FromDecimal(decimal.NewFromInt(14))); err == nil {
		t.Fatal("expected balance below reservation to be rejected")
	}
	for range 2 {
		if err := store.DisableAndReleaseOrderReservation(201, "declined"); err != nil {
			t.Fatal(err)
		}
	}
	updated, err := store.Get(card.ID)
	if err != nil || updated.Enabled || updated.ConsecutiveFailures != 1 || updated.DisabledReason != "declined" || updated.ReservedCount != 0 || !updated.ReservedBalance.IsZero() {
		t.Fatalf("card should be disabled on first failure: %+v err=%v", updated, err)
	}
}

type testUnconfirmedCharge struct {
	ID        uint
	GPTCardID uint
	Charge    money.Amount `gorm:"column:gpt_charge_usdt;type:decimal(20,2)"`
	Estimated bool         `gorm:"column:gpt_charge_estimated"`
}

func newReconciliationStore(t *testing.T, db *gorm.DB) *gptcardgormstore.Store {
	t.Helper()
	if err := db.AutoMigrate(&testUnconfirmedCharge{}); err != nil {
		t.Fatal(err)
	}
	return gptcardgormstore.New(db).WithUnconfirmedCharges(func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&testUnconfirmedCharge{})
	})
}

func TestStoreReconcilesUncertainReservation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}, &gptcarddomain.Reservation{}); err != nil {
		t.Fatal(err)
	}
	store := newReconciliationStore(t, db)
	card := gptcarddomain.Card{Name: "uncertain", EncryptedCard: "encrypted", MaxUses: 2, Balance: money.FromDecimal(decimal.RequireFromString("30.30")), SupportedRegions: []string{"US"}, Enabled: true}
	if err := store.Create(&card); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ReserveForOrder(301, money.FromDecimal(decimal.RequireFromString("15.10")), money.FromDecimal(decimal.NewFromInt(10)), "US"); err != nil {
		t.Fatal(err)
	}
	if started, err := store.BeginReservation(301); err != nil || !started {
		t.Fatalf("begin=%v err=%v", started, err)
	}
	if err := store.ReconcileOrderReservation(301, false, money.Amount{}); err == nil {
		t.Fatal("request still in progress was released")
	}
	if err := db.Create(&testUnconfirmedCharge{ID: 301, GPTCardID: card.ID, Estimated: true}).Error; err != nil {
		t.Fatal(err)
	}
	pending, err := store.ListPendingReservations()
	if err != nil || len(pending) != 1 || pending[0].ProcurementOrderID != 301 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	hold := money.FromDecimal(decimal.RequireFromString("15.20"))
	if _, status, err := store.ReserveForOrder(302, hold, hold, "US"); err != nil || status != "reserved" {
		t.Fatalf("second order: status=%s err=%v", status, err)
	}
	over := money.FromDecimal(decimal.RequireFromString("15.21"))
	if err := store.ReconcileOrderReservation(301, true, money.FromDecimal(decimal.RequireFromString("15.11"))); err == nil {
		t.Fatal("manual charge used another order's hold")
	}
	var unchanged testUnconfirmedCharge
	if err := db.First(&unchanged, 301).Error; err != nil || !unchanged.Estimated {
		t.Fatal("failed reconciliation did not roll back the procurement update")
	}
	if err := store.SettleOrderReservation(302, over); err == nil {
		t.Fatal("automatic charge used another order's hold")
	}
	if err := store.ReconcileOrderReservation(301, false, money.Amount{}); err != nil {
		t.Fatal(err)
	}
	retry := money.FromDecimal(decimal.NewFromInt(14))
	if _, status, err := store.ReserveForOrder(301, retry, retry, "US"); err != nil || status != "reserved" {
		t.Fatalf("retry: status=%s err=%v", status, err)
	}
	if started, err := store.BeginReservation(301); err != nil || !started {
		t.Fatalf("retry begin=%v err=%v", started, err)
	}
	if err := store.ReconcileOrderReservation(301, true, money.FromDecimal(decimal.NewFromInt(12))); err != nil {
		t.Fatal(err)
	}
	updated, err := store.Get(card.ID)
	if err != nil || updated.Balance.String() != "18.30" || updated.ReservedCount != 1 || updated.ReservedBalance.String() != "15.20" || updated.UsedCount != 1 {
		t.Fatalf("card=%+v err=%v", updated, err)
	}
}

func TestRegionFilterBeforeLimitAndReservationLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}, &gptcarddomain.Reservation{}, &gptcarddomain.ExchangeRate{}); err != nil {
		t.Fatal(err)
	}
	store := newReconciliationStore(t, db)
	zero := decimal.Zero
	if err := store.SetExchangeRate(decimal.NewFromInt(7), &zero); err != nil {
		t.Fatal(err)
	}
	rate, err := store.GetExchangeRate()
	if err != nil || !rate.SafetyReserve.IsZero() || !rate.CNYPerUSDT.Equal(decimal.NewFromInt(7)) {
		t.Fatalf("unexpected settings %v %v", rate, err)
	}
	for i := 0; i < 22; i++ {
		card := gptcarddomain.Card{Enabled: true, MaxUses: 2, Balance: money.FromDecimal(decimal.NewFromInt(40))}
		if i > 0 {
			card.SupportedRegions = []string{"US"}
		}
		if i == 21 {
			card.SupportedRegions = []string{"PH", "CL"}
		}
		if err := store.Create(&card); err != nil {
			t.Fatal(err)
		}
	}
	amount := money.FromDecimal(decimal.NewFromInt(12))
	if card, _, err := store.ReserveForOrder(1, amount, amount, "EG"); card != nil || err != nil {
		t.Fatalf("unconfigured card selected: %v", err)
	}
	card, _, err := store.ReserveForOrder(1, amount, amount, "CL")
	if err != nil || card == nil || card.ID != 22 {
		t.Fatalf("expected 22nd card, got %v %v", card, err)
	}
	if err := store.Update(card.ID, map[string]any{"encrypted_card": "changed"}); err == nil {
		t.Fatal("reserved card replaced")
	}
	if started, err := store.BeginReservation(1); err != nil || !started {
		t.Fatalf("start: %v", err)
	}
	if err := store.AcceptReservation(1); err != nil {
		t.Fatal(err)
	}
	if err := store.ReleaseOrderReservation(1); err != nil {
		t.Fatal(err)
	}
	if pending, err := store.ListPendingReservations(); err != nil || len(pending) != 0 {
		t.Fatal("accepted order incorrectly shown for reconciliation")
	}
	for range 2 {
		if err := store.SettleOrderReservation(1, money.Amount{}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.Get(card.ID)
	if err != nil || got.UsedCount != 1 || got.ReservedCount != 0 || got.Balance.StringFixed(2) != "28.00" {
		t.Fatalf("settlement failed: %v %v", got, err)
	}
	if err := store.Update(card.ID, map[string]any{"encrypted_card": "changed"}); err == nil {
		t.Fatal("used card replaced")
	}
}
