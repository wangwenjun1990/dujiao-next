package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/redemption/contract"
)

func TestCorouterRedemptionProtocolAndSecretIsolation(t *testing.T) {
	const remoteID = "11111111-1111-4111-8111-111111111111"
	const rawSession = `{"accessToken":"test-account-token","sessionToken":"test-session-token"}`
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer partner-secret" {
			t.Error("missing partner bearer")
		}
		paths = append(paths, r.URL.Path)
		var body map[string]string
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
		}
		var data any
		switch r.URL.Path {
		case "/recharge/card-keys/verify":
			if body["code"] != "test-voucher" {
				t.Error("wrong voucher")
			}
			data = map[string]any{"recharge_session_id": remoteID, "access_token": "recharge-secret", "card_key_type": "subscription", "plan": map[string]any{"name": "ChatGPT Plus", "platform_code": "chatgpt", "region_name": "菲律宾", "region_code": "PH"}, "session_url": "https://chatgpt.com/api/auth/session", "expires_at": time.Now().Add(15 * time.Minute), "status_expires_at": time.Now().Add(7 * 24 * time.Hour)}
		case "/accounts/subscription/check":
			if body["credential"] != rawSession {
				t.Error("Session must be a complete JSON string")
			}
			data = map[string]any{"account": "buyer@example.invalid", "plan_label": "Free", "account_structure": "personal", "accessToken": "must-not-be-returned"}
		case "/recharge/sessions/" + remoteID + "/submit":
			if r.Header.Get("X-Recharge-Token") != "recharge-secret" || r.Header.Get("Idempotency-Key") != "persistent-idempotency-key" || body["session_payload"] != rawSession {
				t.Error("missing submit credentials or idempotency")
			}
			w.WriteHeader(http.StatusAccepted)
			data = map[string]any{"order_no": "RC1", "status": "pending"}
		case "/recharge/sessions/" + remoteID + "/status":
			if r.Method != http.MethodGet || r.Header.Get("X-Recharge-Token") != "recharge-secret" {
				t.Error("invalid status auth")
			}
			data = map[string]any{"order_no": "RC1", "status": "failed", "message": "请先验证邮箱", "progress_percent": 999, "session_payload": rawSession}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
	}))
	defer server.Close()
	a := &CorouterAdapter{baseURL: server.URL, token: "partner-secret", client: server.Client()}
	ctx := context.Background()
	v, err := a.VerifyRedemption(ctx, "test-voucher")
	if err != nil || v.Plan.RegionCode != "PH" {
		t.Fatalf("verify: %v %v", v, err)
	}
	account, err := a.CheckRedemptionAccount(ctx, rawSession)
	if err != nil || account.Email != "buyer@example.invalid" {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(account)
	if strings.Contains(string(encoded), "must-not-be-returned") {
		t.Fatal("account check forwarded credentials")
	}
	p, err := a.SubmitRedemption(ctx, v.ID, v.Token, "persistent-idempotency-key", rawSession)
	if err != nil || p.Status != "pending" {
		t.Fatal("202 must remain pending", err)
	}
	p, err = a.RedemptionStatus(ctx, v.ID, v.Token)
	if err != nil || p.Percent != 100 || p.CanRetry || p.Message != "请先验证邮箱" {
		t.Fatalf("status: %v %v", p, err)
	}
	encoded, _ = json.Marshal(p)
	if strings.Contains(string(encoded), "test-account-token") {
		t.Fatal("status forwarded credentials")
	}
	if len(paths) != 4 {
		t.Fatalf("requests: %v", paths)
	}
	keys := a.RedemptionVouchers("key-one\r\nkey-two\nhttps://ai.corouter.cc/\n")
	if len(keys) != 2 || keys[1] != "key-two" {
		t.Fatalf("legacy fulfillment keys: %v", keys)
	}
}

type redemptionRoundTrip func(*http.Request) (*http.Response, error)

func (fn redemptionRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestCorouterRedemptionRejectsUnsupportedAndUnsafeCredentialSources(t *testing.T) {
	for _, sample := range []struct {
		platform, source string
		want             error
	}{
		{"claude", "https://chatgpt.com/api/auth/session", contract.ErrUnsupported},
		{"chatgpt", "https://attacker.example/session", contract.ErrUnavailable},
	} {
		a := &CorouterAdapter{baseURL: "https://provider.example", client: &http.Client{Transport: redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
			body, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"card_key_type": "subscription", "recharge_session_id": "11111111-1111-4111-8111-111111111111", "access_token": "test-token", "plan": map[string]string{"platform_code": sample.platform}, "session_url": sample.source}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
		})}}
		if _, err := a.VerifyRedemption(context.Background(), "test-key"); !errors.Is(err, sample.want) {
			t.Errorf("unsafe verification: %v", err)
		}
	}
}

func TestCorouterRedemptionNeverSurfacesRawErrorMessages(t *testing.T) {
	a := &CorouterAdapter{baseURL: "https://provider.example", client: &http.Client{Transport: redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"code":2402,"message":"accessToken=secret-session-and-card-key"}`))}, nil
	})}}
	_, err := a.CheckRedemptionAccount(context.Background(), `{"accessToken":"sensitive"}`)
	if !errors.Is(err, contract.ErrCredential) || strings.Contains(err.Error(), "secret-session") {
		t.Fatalf("unsafe error %v", err)
	}
}

func TestCorouterRedemptionDocumentedBusinessErrors(t *testing.T) {
	for _, sample := range []struct {
		code int
		want error
	}{
		{2402, contract.ErrCredential},
		{2601, contract.ErrCredential},
		{2401, contract.ErrExpired},
		{2606, contract.ErrIneligible},
		{2607, contract.ErrIneligible},
		{2608, contract.ErrIneligible},
		{2305, contract.ErrBusy},
		{2611, contract.ErrBusy},
		{2403, contract.ErrUnavailable},
	} {
		if err := redemptionError(&corouterAPIError{status: http.StatusBadRequest, code: sample.code}); !errors.Is(err, sample.want) {
			t.Errorf("business code %d: %v", sample.code, err)
		}
	}
}
