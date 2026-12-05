package upstream

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/redemption/contract"
	"github.com/google/uuid"
)

var _ contract.Provider = (*CorouterAdapter)(nil)

func (*CorouterAdapter) RedemptionVouchers(payload string) []string {
	var keys []string
	seen := map[string]bool{}
	for _, line := range strings.Split(payload, "\n") {
		key := strings.TrimSpace(line)
		if key == "" {
			continue
		}
		if u, err := url.Parse(key); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			continue
		}
		if seen[key] || len(key) > 512 || strings.ContainsAny(key, " \t\r") {
			return nil
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

func redemptionError(err error) error {
	if err == nil {
		return nil
	}
	var api *corouterAPIError
	if errors.As(err, &api) {
		switch api.code {
		case 2402, 2601:
			return contract.ErrCredential
		case 2401:
			return contract.ErrExpired
		case 2606, 2607, 2608:
			return contract.ErrIneligible
		case 2305, 2611:
			return contract.ErrBusy
		}
	}
	return contract.ErrUnavailable
}

func (a *CorouterAdapter) VerifyRedemption(ctx context.Context, code string) (*contract.Verified, error) {
	var data struct {
		ID              string        `json:"recharge_session_id"`
		Token           string        `json:"access_token"`
		Type            string        `json:"card_key_type"`
		Plan            contract.Plan `json:"plan"`
		URL             string        `json:"session_url"`
		ExpiresAt       time.Time     `json:"expires_at"`
		StatusExpiresAt time.Time     `json:"status_expires_at"`
	}
	if err := a.request(ctx, http.MethodPost, "/recharge/card-keys/verify", map[string]string{"code": code}, &data); err != nil {
		return nil, redemptionError(err)
	}
	if data.Type != "subscription" || data.Plan.Platform != "chatgpt" {
		return nil, contract.ErrUnsupported
	}
	if _, err := uuid.Parse(data.ID); err != nil || data.Token == "" || strings.ContainsAny(data.Token, "\r\n") {
		return nil, contract.ErrUnavailable
	}
	// Only the official credential source is exposed as a clickable browser URL.
	if data.URL != "https://chatgpt.com/api/auth/session" {
		return nil, contract.ErrUnavailable
	}
	return &contract.Verified{ID: data.ID, Token: data.Token, Plan: data.Plan, CredentialURL: data.URL, ExpiresAt: data.ExpiresAt, StatusExpiresAt: data.StatusExpiresAt}, nil
}

func (a *CorouterAdapter) CheckRedemptionAccount(ctx context.Context, credential string) (*contract.Account, error) {
	var data struct {
		contract.Account
		Structure   string `json:"account_structure"`
		Delinquent  bool   `json:"is_delinquent"`
		Deactivated bool   `json:"is_deactivated"`
	}
	if err := a.request(ctx, http.MethodPost, "/accounts/subscription/check", map[string]string{"credential": credential}, &data); err != nil {
		return nil, redemptionError(err)
	}
	if data.Structure != "personal" || data.Delinquent || data.Deactivated || data.Email == "" {
		return nil, contract.ErrIneligible
	}
	return &data.Account, nil
}

func (a *CorouterAdapter) SubmitRedemption(ctx context.Context, sessionID, token, key, credential string) (*contract.Progress, error) {
	var data contract.Progress
	err := a.requestWithHeaders(ctx, http.MethodPost, "/recharge/sessions/"+url.PathEscape(sessionID)+"/submit", map[string]string{"session_payload": credential}, &data, map[string]string{"X-Recharge-Token": token, "Idempotency-Key": key})
	if err != nil {
		return nil, redemptionError(err)
	}
	if data.OrderNo == "" || data.Status == "" {
		return nil, contract.ErrUnavailable
	}
	return &data, nil
}

func (a *CorouterAdapter) RedemptionStatus(ctx context.Context, sessionID, token string) (*contract.Progress, error) {
	var data contract.Progress
	err := a.requestWithHeaders(ctx, http.MethodGet, "/recharge/sessions/"+url.PathEscape(sessionID)+"/status", nil, &data, map[string]string{"X-Recharge-Token": token})
	if err != nil {
		return nil, redemptionError(err)
	}
	if data.Status == "" {
		return nil, contract.ErrUnavailable
	}
	data.Percent = max(0, min(100, data.Percent))
	return &data, nil
}
