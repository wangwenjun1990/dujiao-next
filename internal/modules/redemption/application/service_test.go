package application_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	appcrypto "github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/modules/redemption/application"
	"github.com/dujiao-next/internal/modules/redemption/contract"
	"github.com/dujiao-next/internal/modules/redemption/domain"
	"github.com/dujiao-next/internal/modules/redemption/infrastructure/gormstore"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const credential = `{"accessToken":"sensitive-session-token","user":{"email":"buyer@example.invalid"}}`

type provider struct {
	verifications   []string
	submitKeys      []string
	checks          int
	submitError     error
	checkError      error
	progress        contract.Progress
	entered, resume chan struct{}
}

func (p *provider) RedemptionVouchers(payload string) []string { return strings.Split(payload, "\n") }
func (p *provider) VerifyRedemption(_ context.Context, code string) (*contract.Verified, error) {
	p.verifications = append(p.verifications, code)
	return &contract.Verified{ID: uuid.NewString(), Token: "secret-recharge-token", CredentialURL: "https://chatgpt.com/api/auth/session", Plan: contract.Plan{Name: "Plus", Platform: "chatgpt", RegionCode: "PH"}, ExpiresAt: time.Now().Add(15 * time.Minute), StatusExpiresAt: time.Now().Add(7 * 24 * time.Hour)}, nil
}
func (p *provider) CheckRedemptionAccount(context.Context, string) (*contract.Account, error) {
	p.checks++
	if p.checkError != nil {
		return nil, p.checkError
	}
	return &contract.Account{Email: "buyer@example.invalid", Plan: "Free"}, nil
}
func (p *provider) SubmitRedemption(_ context.Context, _, _, key, _ string) (*contract.Progress, error) {
	p.submitKeys = append(p.submitKeys, key)
	if p.entered != nil {
		close(p.entered)
		<-p.resume
	}
	if p.submitError != nil {
		return nil, p.submitError
	}
	return &contract.Progress{OrderNo: "RC1", Status: "pending"}, nil
}
func (p *provider) RedemptionStatus(context.Context, string, string) (*contract.Progress, error) {
	result := p.progress
	return &result, nil
}

type fixture struct {
	t       *testing.T
	db      *gorm.DB
	store   *gormstore.Store
	p       *provider
	source  *contract.Source
	service *application.Service
}

func setup(t *testing.T) *fixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&domain.Session{}); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, db: db, store: gormstore.New(db), p: &provider{progress: contract.Progress{OrderNo: "RC1", Status: "processing"}}, source: &contract.Source{OrderID: 10, ConnectionID: 20, Payload: "voucher-first\nvoucher-second", CanSubmit: true}}
	f.service = f.newService()
	return f
}
func (f *fixture) newService() *application.Service {
	return application.New(f.store, func(_ context.Context, a contract.Access, no string) (*contract.Source, error) {
		if no != "ORDER1" || (a.UserID != 5 && (a.Email != "guest@example.invalid" || a.Password != "order-password")) {
			return nil, contract.ErrNotFound
		}
		copy := *f.source
		return &copy, nil
	}, func(context.Context, uint) (contract.Provider, error) { return f.p, nil }, "test-app-secret")
}
func (f *fixture) run(action, raw string) (*contract.View, error) {
	return f.service.Execute(context.Background(), contract.Access{UserID: 5}, "ORDER1", 1, action, raw)
}
func (f *fixture) prepare() {
	f.t.Helper()
	if _, err := f.run("start", ""); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.run("check", credential); err != nil {
		f.t.Fatal(err)
	}
}

func TestOrderOwnershipAndMultipleVouchers(t *testing.T) {
	f := setup(t)
	for _, a := range []contract.Access{{UserID: 6}, {Email: "guest@example.invalid", Password: "wrong"}} {
		if _, err := f.service.List(context.Background(), a, "ORDER1"); !errors.Is(err, contract.ErrNotFound) {
			t.Fatalf("unauthorized: %v", err)
		}
	}
	views, err := f.service.List(context.Background(), contract.Access{Email: "guest@example.invalid", Password: "order-password"}, "ORDER1")
	if err != nil || len(views) != 2 {
		t.Fatalf("guest views: %v %v", views, err)
	}
	f.prepare()
	if len(f.p.verifications) != 1 || f.p.verifications[0] != "voucher-second" {
		t.Fatal("wrong voucher selected")
	}
	var row domain.Session
	if err := f.db.Where("order_id = ? AND voucher_index = ?", 10, 1).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.TokenCipher == "secret-recharge-token" || strings.Contains(row.ViewJSON, "secret-recharge-token") || strings.Contains(row.ViewJSON, "sensitive-session-token") {
		t.Fatal("secret persisted in plaintext")
	}
	plain, err := appcrypto.Decrypt(appcrypto.DeriveKey("test-app-secret"), row.TokenCipher)
	if err != nil || plain != "secret-recharge-token" {
		t.Fatal("recovery token is not decryptable")
	}
	if _, err := f.service.Execute(context.Background(), contract.Access{UserID: 5}, "ORDER1", 2, "start", ""); !errors.Is(err, contract.ErrNotFound) {
		t.Fatalf("invalid slot: %v", err)
	}
}

func TestUnknownSubmissionSurvivesRestartAndReusesExactRequest(t *testing.T) {
	f := setup(t)
	f.prepare()
	if _, err := f.run("submit", credential+" "); !errors.Is(err, contract.ErrConflict) {
		t.Fatalf("changed account accepted: %v", err)
	}
	f.p.submitError = contract.ErrUnavailable
	if _, err := f.run("submit", credential); !errors.Is(err, contract.ErrUnavailable) {
		t.Fatalf("unknown result: %v", err)
	}
	firstKey := f.p.submitKeys[0]
	f.service = f.newService()
	views, err := f.service.List(context.Background(), contract.Access{UserID: 5}, "ORDER1")
	if err != nil || views[1].Stage != "submitting" {
		t.Fatalf("claim not recovered: %v %v", views, err)
	}
	if _, err := f.run("start", ""); err != nil || len(f.p.verifications) != 1 {
		t.Fatal("created a fresh session for unknown payment")
	}
	if _, err := f.run("check", credential); !errors.Is(err, contract.ErrConflict) {
		t.Fatal("changed an uncertain submission")
	}
	f.p.submitError = nil
	view, err := f.run("submit", credential)
	if err != nil || view.Stage != "progress" || view.Progress.Status != "pending" {
		t.Fatalf("submit: %v %v", view, err)
	}
	if len(f.p.submitKeys) != 2 || f.p.submitKeys[1] != firstKey {
		t.Fatal("idempotency key changed on network retry")
	}
	f.p.progress = contract.Progress{OrderNo: "RC1", Status: "succeeded", Percent: 100}
	view, err = f.run("status", "")
	if err != nil || view.Stage != "complete" || view.Progress.Status != "succeeded" {
		t.Fatalf("completion: %v %v", view, err)
	}
	if _, err := f.run("submit", credential); err != nil || len(f.p.submitKeys) != 2 {
		t.Fatal("resubmitted completed subscription")
	}
}

func TestConcurrentTabsCannotSubmitTwice(t *testing.T) {
	f := setup(t)
	f.prepare()
	f.p.entered, f.p.resume = make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	var firstErr error
	go func() { defer wg.Done(); _, firstErr = f.run("submit", credential) }()
	select {
	case <-f.p.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("submit did not start")
	}
	_, err := f.run("submit", credential)
	close(f.p.resume)
	wg.Wait()
	if !errors.Is(err, contract.ErrBusy) || firstErr != nil || len(f.p.submitKeys) != 1 {
		t.Fatalf("parallel submit: %v %v", err, firstErr)
	}
}

func TestFailedCheckInvalidatesOldConfirmation(t *testing.T) {
	f := setup(t)
	f.prepare()
	f.p.checkError = contract.ErrCredential
	if _, err := f.run("check", credential); !errors.Is(err, contract.ErrCredential) {
		t.Fatal(err)
	}
	if _, err := f.run("submit", credential); !errors.Is(err, contract.ErrCheckRequired) {
		t.Fatal("stale confirmation submitted")
	}
}

func TestRetryRequiresExplicitFinalPermission(t *testing.T) {
	for _, retry := range []bool{false, true} {
		t.Run(map[bool]string{false: "forbidden", true: "permitted"}[retry], func(t *testing.T) {
			f := setup(t)
			f.prepare()
			if _, err := f.run("submit", credential); err != nil {
				t.Fatal(err)
			}
			f.p.progress = contract.Progress{OrderNo: "RC1", Status: "failed", CanRetry: retry}
			if _, err := f.run("status", ""); err != nil {
				t.Fatal(err)
			}
			view, err := f.run("start", "")
			if err != nil {
				t.Fatal(err)
			}
			if retry && (len(f.p.verifications) != 2 || view.Stage != "credential") {
				t.Fatal("retry did not create a new check")
			}
			if !retry && (len(f.p.verifications) != 1 || view.Stage != "complete") {
				t.Fatal("unsafe retry allowed")
			}
		})
	}
}

func TestRefundBlocksNewSubmissionButAllowsReconciliation(t *testing.T) {
	f := setup(t)
	f.prepare()
	if _, err := f.run("submit", credential); err != nil {
		t.Fatal(err)
	}
	f.source.CanSubmit = false
	for _, action := range []string{"start", "check", "submit"} {
		if _, err := f.run(action, credential); !errors.Is(err, contract.ErrUnavailable) {
			t.Fatalf("refund allowed %s", action)
		}
	}
	f.p.progress = contract.Progress{OrderNo: "RC1", Status: "succeeded"}
	view, err := f.run("status", "")
	if err != nil || view.CanSubmit || view.Progress.Status != "succeeded" {
		t.Fatalf("refund reconciliation: %v %v", view, err)
	}
}

func TestTerminalStatusCanBeReconciledWithoutAllowingSuccessfulRetry(t *testing.T) {
	f := setup(t)
	f.prepare()
	if _, err := f.run("submit", credential); err != nil {
		t.Fatal(err)
	}
	f.p.progress = contract.Progress{OrderNo: "RC1", Status: "failed"}
	if _, err := f.run("status", ""); err != nil {
		t.Fatal(err)
	}
	// The provider can reconcile an initially uncertain failure after it ended.
	f.p.progress = contract.Progress{OrderNo: "RC1", Status: "succeeded", CanRetry: true}
	view, err := f.run("status", "")
	if err != nil || view.Progress.Status != "succeeded" || view.Stage != "complete" {
		t.Fatalf("terminal reconciliation: %v %v", view, err)
	}
	view, err = f.run("start", "")
	if err != nil || view.Stage != "complete" || len(f.p.verifications) != 1 || len(f.p.submitKeys) != 1 {
		t.Fatal("reopened a reconciled successful payment")
	}
}

func TestIneligibleAccountAndExpiredSessionDoNotCreateAnotherPayment(t *testing.T) {
	f := setup(t)
	f.prepare()
	f.p.submitError = contract.ErrIneligible
	if _, err := f.run("submit", credential); !errors.Is(err, contract.ErrIneligible) {
		t.Fatal(err)
	}
	if _, err := f.run("submit", credential); !errors.Is(err, contract.ErrCheckRequired) {
		t.Fatal("eligibility rejection did not reset confirmation")
	}
	if _, err := f.run("check", credential); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&domain.Session{}).Where("order_id = ? AND voucher_index = ?", 10, 1).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.run("submit", credential); !errors.Is(err, contract.ErrExpired) {
		t.Fatal("expired session submitted")
	}
	if len(f.p.submitKeys) != 1 {
		t.Fatal("extra provider submission")
	}
}
