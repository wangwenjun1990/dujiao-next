package upstream

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
)

func TestSafeBodyRedactsCredentialsAndKeepsUsefulFields(t *testing.T) {
	got := safeBody(`{"api_key":"secret","session_cipher":"session-data","normal":"keep","card":{"number":"4111111111111111","cvc":"123"}}`)
	for _, secret := range []string{"secret", "session-data", "4111111111111111", "123"} {
		if strings.Contains(got, secret) {
			t.Fatalf("body leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "keep") || !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("expected safe fields and redaction marker, got %s", got)
	}
}

func TestSafeHeadersRedactsAuthentication(t *testing.T) {
	headers := http.Header{"Authorization": {"Bearer private"}, "X-Api-Key": {"private-key"}, "Content-Type": {"application/json"}}
	raw, _ := json.Marshal(headers)
	got := safeHeaders(string(raw))
	if strings.Contains(got, "private") {
		t.Fatalf("headers leaked credentials: %s", got)
	}
	if !strings.Contains(got, "application/json") {
		t.Fatalf("non-sensitive header lost: %s", got)
	}
}

func TestObserveRequestRedactsURLQuery(t *testing.T) {
	old := requestObserver.fn
	defer SetRequestObserver(old)
	var captured RequestLog
	SetRequestObserver(func(entry RequestLog) { captured = entry })
	observeRequest(RequestLog{URL: "https://upstream.test/orders?api_key=secret&status=paid"})
	if captured.RequestID == "" {
		t.Fatal("request id was not generated")
	}
	if strings.Contains(captured.URL, "secret") || !strings.Contains(captured.URL, "status=paid") {
		t.Fatalf("unexpected sanitized URL %q", captured.URL)
	}
}

func TestOnlyGPTAdapterRecordsRequestLog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"balance":"0","user":{"id":"test"}}`))
	}))
	defer server.Close()
	defer SetRequestObserver(requestObserver.fn)
	var entries []RequestLog
	SetRequestObserver(func(entry RequestLog) { entries = append(entries, entry) })
	conn := &siteconnectiondomain.Connection{ID: 1, BaseURL: server.URL, ApiKey: "test-api-key"}
	if _, err := NewDujiaoNextAdapter(conn, t.TempDir()).Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("ordinary adapter logged a full request")
	}
	if _, err := NewGPTAPIAdapter(conn).Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Protocol != "gpt-api" || strings.Contains(entries[0].RequestHeaders, conn.ApiKey) {
		t.Fatal("expected one sanitized GPT API log")
	}
}
