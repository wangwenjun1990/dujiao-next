package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/logger"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestGPTAPIAdapterCreateOrderUsesPlanAndAPIKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/subscribe" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-API-Key"); got != "xy_test" {
			t.Fatalf("unexpected API key %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer xy_test" {
			t.Fatalf("unexpected authorization header %q", got)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["planId"] != "pro20" {
			t.Fatalf("expected pro20 plan, got %#v", body["planId"])
		}
		if body["regionCode"] != "US" || body["currency"] != "USD" {
			t.Fatalf("expected regionCode, got %#v", body["regionCode"])
		}
		if session, ok := body["session"].(map[string]interface{}); !ok || session["accessToken"] != "session-token" {
			t.Fatalf("expected decoded session JSON, got %#v", body["session"])
		}
		if body["cardKey"] != `{"number":"4111111111111111"}` {
			t.Fatalf("expected cardKey, got %#v", body["cardKey"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"task_id":"task-123","status":"queued"}`))
	}))
	defer server.Close()

	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL, ApiKey: "xy_test"})
	result, err := adapter.CreateOrder(context.Background(), CreateUpstreamOrderReq{
		GPTPlanID: "pro20", GPTRegion: "US", GPTCurrency: "USD",
		SKUID: 999,
		ManualFormData: jsonmap.JSON{
			"planId":     "wrong",
			"regionCode": "PH", "region_code": "PH", "currency": "PHP",
			"session_json": `{"accessToken":"session-token"}`,
			"card_key":     `{"number":"4111111111111111"}`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.OrderNo != "task-123" {
		t.Fatalf("unexpected result %#v", result)
	}
}

func TestGPTAPIAdapterCreateOrderMapsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"INVALID_API_KEY","message":"bad key"}`))
	}))
	defer server.Close()

	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL, ApiKey: "bad"})
	result, err := adapter.CreateOrder(context.Background(), CreateUpstreamOrderReq{GPTPlanID: "plus", GPTRegion: "PH", GPTCurrency: "PHP", SKUID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.ErrorCode != "unauthorized" {
		t.Fatalf("unexpected mapped error %#v", result)
	}
}

func TestGPTAPIHasNoImportCatalog(t *testing.T) {
	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{})
	products, err := adapter.ListProducts(context.Background(), ListProductsOpts{})
	if err != nil || len(products.Items) != 0 {
		t.Fatalf("unexpected import catalog: %v %v", products, err)
	}
	if _, err := adapter.GetProduct(context.Background(), 1); err != ErrUpstreamProductUnavailable {
		t.Fatalf("unexpected product: %v", err)
	}
	if res, err := adapter.CreateOrder(context.Background(), CreateUpstreamOrderReq{SKUID: 1, ManualFormData: jsonmap.JSON{"plan_id": "plus", "region_code": "PH", "currency": "PHP"}}); err != nil || res.OK || res.ErrorCode != "invalid_request" {
		t.Fatal("accepted missing snapshot")
	}
}

func TestGPTAPIAdapterGetOrderByNoMapsStatuses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orders/task-123" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"task":{"id":"task-123","status":"succeeded","card":{"number":"should-not-be-delivered"}}}`))
	}))
	defer server.Close()

	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL, ApiKey: "xy_test"})
	detail, err := adapter.GetOrderByNo(context.Background(), "task-123")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != "completed" || detail.Fulfillment == nil {
		t.Fatalf("unexpected detail %#v", detail)
	}
	if got := detail.Fulfillment.DeliveryData["card"].(string); got != "[redacted]" {
		t.Fatalf("card data was not redacted: %q", got)
	}
}

func TestGPTAPIAdapterGetOrderByNoKeepsPendingStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"processing"}`))
	}))
	defer server.Close()

	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL})
	detail, err := adapter.GetOrderByNo(context.Background(), "task-456")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != "processing" || detail.Fulfillment != nil {
		t.Fatalf("unexpected detail %#v", detail)
	}
}

func TestGPTAPIDiagnostics(t *testing.T) {
	var logs bytes.Buffer
	old := logger.L
	logger.L = zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logs), zap.InfoLevel))
	defer func() { logger.L = old }()
	for _, tc := range []struct {
		status         int
		response, code string
	}{
		{400, `{"error":{"code":"invalid_proxy","message":"secret-proxy"},"ok":false}`, "invalid_proxy"},
		{400, `{"error":"Session 不是合法 JSON","ok":false}`, "invalid_session_json"},
		{200, `{"error":{"code":"invalid_proxy","message":"secret-session"},"ok":false}`, "invalid_proxy"},
	} {
		logs.Reset()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.response))
		}))
		adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL, ApiKey: "secret-api"})
		result, err := adapter.CreateOrder(context.Background(), CreateUpstreamOrderReq{GPTPlanID: "plus", GPTRegion: "PH", GPTCurrency: "PHP", TraceID: "trace-test", SKUID: 1, ManualFormData: jsonmap.JSON{
			"session_json": `{"accessToken":"secret-session"}`, "proxy": "secret-proxy", "card_key": "secret-key", "card": map[string]any{"number": "secret-number"},
		}})
		server.Close()
		if err != nil || result.OK || result.ErrorCode != "invalid_request" || !strings.Contains(result.ErrorMessage, tc.code) {
			t.Fatalf("unexpected result: %#v %v", result, err)
		}
		for _, field := range []string{"gpt_api_request_failed", "trace-test", "request_fields", "response_fields", "http_status", "elapsed_ms", tc.code} {
			if !strings.Contains(logs.String(), field) {
				t.Errorf("missing %s", field)
			}
		}
		if strings.Contains(logs.String(), "secret-") {
			t.Fatal("credentials leaked into diagnostics")
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/account":
			_, _ = w.Write([]byte(`{"ok":true,"balance":0,"user":{"id":"secret-user","email":"secret-email"}}`))
		case "/api/v1/orders/task-1":
			_, _ = w.Write([]byte(`{"task":{"status":"new_state","diagnostic":{"summary":"secret-summary"},"extra":"secret-value"}}`))
		default:
			_, _ = w.Write([]byte("secret-non-json"))
		}
	}))
	defer server.Close()
	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL})
	if result, err := adapter.Ping(context.Background()); err != nil || result.Balance != "0" {
		t.Fatal("account query failed")
	}
	if _, err := adapter.GetOrderByNo(context.Background(), "task-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.GetOrderByNo(context.Background(), "task-2"); err == nil {
		t.Fatal("expected decode failure")
	}
	for _, field := range []string{"gpt_api_unrecognized_order_status", "new_state", "task.extra", "decode", "user.email"} {
		if !strings.Contains(logs.String(), field) {
			t.Errorf("missing %s", field)
		}
	}
	if strings.Contains(logs.String(), "secret-") {
		t.Fatal("response values leaked into diagnostics")
	}
}

func TestGPTAPIErrorMessageIsLoggedAfterCredentialRedaction(t *testing.T) {
	var logs bytes.Buffer
	old := logger.L
	logger.L = zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logs), zap.InfoLevel))
	defer func() { logger.L = old }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid request for secret-session with secret-number via secret-proxy using secret-key and secret-api"}`))
	}))
	defer server.Close()

	adapter := NewGPTAPIAdapter(&siteconnectiondomain.Connection{BaseURL: server.URL, ApiKey: "secret-api"})
	_, _ = adapter.CreateOrder(context.Background(), CreateUpstreamOrderReq{
		GPTPlanID: "pro20", GPTRegion: "US", GPTCurrency: "USD",
		SKUID: 1,
		ManualFormData: jsonmap.JSON{
			"session_json": `{"accessToken":"secret-session"}`,
			"proxy":        "secret-proxy",
			"card_key":     "secret-key",
			"card":         map[string]any{"number": "secret-number"},
		},
	})

	if !strings.Contains(logs.String(), "invalid request for [redacted] with [redacted] via [redacted] using [redacted] and [redacted]") {
		t.Fatalf("sanitized upstream error message was not logged: %s", logs.String())
	}
	if strings.Contains(logs.String(), "secret-") {
		t.Fatalf("credential leaked into diagnostics: %s", logs.String())
	}
}
