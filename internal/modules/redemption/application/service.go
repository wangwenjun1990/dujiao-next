package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	appcrypto "github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/modules/redemption/contract"
	"github.com/dujiao-next/internal/modules/redemption/domain"
	"github.com/google/uuid"
)

type Service struct {
	store     contract.Store
	sources   contract.SourceResolver
	providers contract.ProviderResolver
	key       []byte
}

func New(store contract.Store, sources contract.SourceResolver, providers contract.ProviderResolver, secret string) *Service {
	return &Service{store: store, sources: sources, providers: providers, key: appcrypto.DeriveKey(secret)}
}

func (s *Service) digest(value string) string {
	h := hmac.New(sha256.New, s.key)
	_, _ = h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}

func readView(row *domain.Session, allowed bool) contract.View {
	v := contract.View{Index: row.VoucherIndex, Stage: "available"}
	if row.ViewJSON != "" {
		_ = json.Unmarshal([]byte(row.ViewJSON), &v)
	}
	v.Index, v.CanSubmit = row.VoucherIndex, allowed
	return v
}

func (s *Service) source(ctx context.Context, access contract.Access, orderNo string) (*contract.Source, contract.Provider, []string, error) {
	src, err := s.sources(ctx, access, orderNo)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := s.providers(ctx, src.ConnectionID)
	if err != nil {
		return nil, nil, nil, err
	}
	keys := p.RedemptionVouchers(src.Payload)
	if len(keys) == 0 || len(keys) > 50 {
		return nil, nil, nil, contract.ErrUnsupported
	}
	return src, p, keys, nil
}

func (s *Service) List(ctx context.Context, access contract.Access, orderNo string) ([]contract.View, error) {
	src, _, keys, err := s.source(ctx, access, orderNo)
	if errors.Is(err, contract.ErrUnsupported) {
		return []contract.View{}, nil
	}
	if err != nil {
		return nil, err
	}
	views := make([]contract.View, 0, len(keys))
	for i := range keys {
		row, err := s.store.GetOrCreate(ctx, src.OrderID, i)
		if err != nil {
			return nil, err
		}
		views = append(views, readView(row, src.CanSubmit))
	}
	return views, nil
}

// Execute serializes operations per purchased voucher across tabs and processes.
// The lease covers short HTTP calls only; no database transaction spans a call.
func (s *Service) Execute(ctx context.Context, access contract.Access, orderNo string, index int, action, credential string) (*contract.View, error) {
	if action != "start" && action != "check" && action != "submit" && action != "status" {
		return nil, contract.ErrNotFound
	}
	src, p, keys, err := s.source(ctx, access, orderNo)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(keys) {
		return nil, contract.ErrNotFound
	}
	row, err := s.store.GetOrCreate(ctx, src.OrderID, index)
	if err != nil {
		return nil, err
	}
	lease := uuid.NewString()
	ok, err := s.store.Acquire(ctx, row.ID, lease, time.Now().UTC().Add(90*time.Second))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, contract.ErrBusy
	}
	// Persist accepted/unknown outcomes even if the shopper closes the browser.
	opctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 35*time.Second)
	defer cancel()
	rowID := row.ID
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = s.store.Release(clean, rowID, lease)
	}()
	row, err = s.store.GetOrCreate(opctx, src.OrderID, index)
	if err != nil {
		return nil, err
	}
	if row.VoucherHash != "" && (row.ConnectionID != src.ConnectionID || row.VoucherHash != s.digest(keys[index])) {
		return nil, contract.ErrConflict
	}
	view := readView(row, src.CanSubmit)
	if action != "status" && !src.CanSubmit {
		return nil, contract.ErrUnavailable
	}
	save := func() error {
		raw, err := json.Marshal(view)
		if err != nil {
			return err
		}
		row.ViewJSON = string(raw)
		return s.store.Save(opctx, row, lease)
	}
	if action == "start" {
		if row.Submitted && (view.Progress == nil || !terminal(view.Progress.Status) || view.Progress.Status == "succeeded" || !view.Progress.CanRetry) {
			return &view, nil
		}
		if row.RemoteID != "" && !row.Submitted && time.Now().Before(row.ExpiresAt) {
			return &view, nil
		}
		verified, err := p.VerifyRedemption(opctx, keys[index])
		if err != nil {
			return nil, err
		}
		if verified.ID == "" || verified.Token == "" || !verified.ExpiresAt.After(time.Now()) || !verified.StatusExpiresAt.After(verified.ExpiresAt) {
			return nil, contract.ErrUnavailable
		}
		cipher, err := appcrypto.Encrypt(s.key, verified.Token)
		if err != nil {
			return nil, err
		}
		row.ConnectionID, row.VoucherHash = src.ConnectionID, s.digest(keys[index])
		row.RemoteID, row.TokenCipher = verified.ID, cipher
		row.ExpiresAt, row.StatusExpiresAt = verified.ExpiresAt, verified.StatusExpiresAt
		row.SubmitKey, row.CredentialHash, row.Submitted = "", "", false
		view = contract.View{Index: index, Plan: &verified.Plan, CredentialURL: verified.CredentialURL, Stage: "credential", CanSubmit: src.CanSubmit}
		if err := save(); err != nil {
			return nil, err
		}
		return &view, nil
	}
	if row.RemoteID == "" {
		return nil, contract.ErrCheckRequired
	}
	if action == "status" {
		if !row.Submitted {
			return &view, nil
		}
		if !time.Now().Before(row.StatusExpiresAt) {
			if view.Progress != nil && terminal(view.Progress.Status) {
				return &view, nil
			}
			return nil, contract.ErrExpired
		}
		token, err := appcrypto.Decrypt(s.key, row.TokenCipher)
		if err != nil {
			return nil, contract.ErrUnavailable
		}
		progress, err := p.RedemptionStatus(opctx, row.RemoteID, token)
		if err != nil {
			return nil, err
		}
		view.Progress, view.Stage = progress, "progress"
		if terminal(progress.Status) {
			view.Stage = "complete"
		}
		if err := save(); err != nil {
			return nil, err
		}
		return &view, nil
	}
	var credentialObject map[string]json.RawMessage
	if credential == "" || len(credential) > 65536 || json.Unmarshal([]byte(credential), &credentialObject) != nil || credentialObject == nil {
		return nil, contract.ErrCredential
	}
	digest := s.digest(credential)
	if action == "check" {
		if row.Submitted {
			return nil, contract.ErrConflict
		}
		if !time.Now().Before(row.ExpiresAt) {
			return nil, contract.ErrExpired
		}
		// Invalidate an earlier confirmation before checking a different credential.
		row.CredentialHash, view.Account, view.Stage = "", nil, "credential"
		if err := save(); err != nil {
			return nil, err
		}
		account, err := p.CheckRedemptionAccount(opctx, credential)
		if err != nil {
			return nil, err
		}
		row.CredentialHash, view.Account, view.Stage = digest, account, "confirm"
		if err := save(); err != nil {
			return nil, err
		}
		return &view, nil
	}
	if row.CredentialHash == "" || view.Account == nil {
		return nil, contract.ErrCheckRequired
	}
	if row.CredentialHash != digest {
		return nil, contract.ErrConflict
	}
	if row.Submitted && view.Progress != nil && terminal(view.Progress.Status) {
		return &view, nil
	}
	if !time.Now().Before(row.ExpiresAt) {
		return nil, contract.ErrExpired
	}
	if row.SubmitKey == "" {
		row.SubmitKey = uuid.NewString()
	}
	row.Submitted, view.Stage = true, "submitting"
	// A durable claim precedes the external side effect. Unknown results retain
	// this same key and exact credential digest, including after server restarts.
	if err := save(); err != nil {
		return nil, err
	}
	token, err := appcrypto.Decrypt(s.key, row.TokenCipher)
	if err != nil {
		return nil, contract.ErrUnavailable
	}
	progress, err := p.SubmitRedemption(opctx, row.RemoteID, token, row.SubmitKey, credential)
	if err != nil {
		if errors.Is(err, contract.ErrIneligible) {
			// Provider explicitly guarantees that no order/payment was created.
			row.Submitted, row.SubmitKey, row.CredentialHash = false, "", ""
			view.Stage, view.Account = "credential", nil
			if saveErr := save(); saveErr != nil {
				return nil, saveErr
			}
		}
		return nil, err
	}
	view.Progress, view.Stage = progress, "progress"
	if terminal(progress.Status) {
		view.Stage = "complete"
	}
	if err := save(); err != nil {
		return nil, err
	}
	return &view, nil
}

func terminal(status string) bool {
	return status == "succeeded" || status == "failed" || status == "already_active" || status == "canceled"
}
