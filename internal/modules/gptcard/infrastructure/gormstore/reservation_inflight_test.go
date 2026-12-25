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

func TestStoreBlocksAnotherSubmissionWhileOrderReservationIsInFlight(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&gptcarddomain.Card{}, &gptcarddomain.Reservation{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := gptcardgormstore.New(db)
	card := gptcarddomain.Card{Name: "in-flight", EncryptedCard: "encrypted", MaxUses: 2, Balance: money.FromDecimal(decimal.NewFromInt(30)), SupportedRegions: []string{"US"}, Enabled: true}
	if err := store.Create(&card); err != nil {
		t.Fatalf("create: %v", err)
	}

	amount := money.FromDecimal(decimal.NewFromInt(15))
	if _, status, err := store.ReserveForOrder(401, amount, money.FromDecimal(decimal.NewFromInt(10)), "US"); err != nil || status != "reserved" {
		t.Fatalf("reserve status=%s err=%v", status, err)
	}
	if started, err := store.BeginReservation(401); err != nil || !started {
		t.Fatalf("begin reservation: started=%v err=%v", started, err)
	}

	if _, status, err := store.ReserveForOrder(401, amount, money.FromDecimal(decimal.NewFromInt(10)), "US"); err != nil || status != "in_flight" {
		t.Fatalf("second reserve status=%s err=%v", status, err)
	}
	if started, err := store.BeginReservation(401); err != nil || started {
		t.Fatalf("second begin must be blocked: started=%v err=%v", started, err)
	}
}
