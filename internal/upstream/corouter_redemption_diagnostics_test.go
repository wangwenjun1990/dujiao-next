package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/modules/redemption/contract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestCorouterRedemptionDiagnosticsDoNotExposeCredentials(t *testing.T) {
	const secret = "secret-from-provider-or-session"
	for _, sample := range []struct {
		name, operation, body, reason string
		status, code                  int
		codeKnown, challenge, timeout bool
		transportError, readError     bool
	}{
		{name: "business_rejection", operation: "submit", status: 400, code: 2403, codeKnown: true,
			body: `{"code":2403,"message":"` + secret + `"}`, reason: "api_rejected"},
		{name: "status_rejection", operation: "status", status: 403, code: 1003, codeKnown: true,
			body: `{"code":1003,"message":"` + secret + `"}`, reason: "api_rejected"},
		{name: "cloudflare_html", operation: "status", status: 403, challenge: true,
			body: "<html>" + secret + "</html>", reason: "invalid_envelope"},
		{name: "missing_code", operation: "status", status: 200,
			body: `{"message":"` + secret + `"}`, reason: "invalid_envelope"},
		{name: "invalid_data", operation: "status", status: 200, codeKnown: true,
			body: `{"code":0,"data":"` + secret + `"}`, reason: "invalid_response_data"},
		{name: "missing_submit_progress", operation: "submit", status: 200,
			body: `{"code":0,"data":{"message":"` + secret + `"}}`, reason: "missing_submit_progress"},
		{name: "missing_status_progress", operation: "status", status: 200,
			body: `{"code":0,"data":{"message":"` + secret + `"}}`, reason: "missing_status_progress"},
		{name: "network_error", operation: "submit", transportError: true, reason: "request_failed"},
		{name: "timeout", operation: "submit", transportError: true, timeout: true, reason: "request_failed"},
		{name: "body_read_error", operation: "status", status: 200, readError: true, reason: "invalid_response_body"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			core, entries := observer.New(zap.ErrorLevel)
			previous := logger.L
			logger.L = zap.New(core)
			t.Cleanup(func() { logger.L = previous })
			a := &CorouterAdapter{baseURL: "https://provider.example", token: "partner-secret",
				client: &http.Client{Transport: redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
					if sample.transportError {
						if sample.timeout {
							return nil, fmt.Errorf("%s: %w", secret, context.DeadlineExceeded)
						}
						return nil, errors.New(secret)
					}
					var body io.Reader = strings.NewReader(sample.body)
					if sample.readError {
						body = iotest.ErrReader(errors.New(secret))
					}
					header := http.Header{"X-Untrusted": {secret}}
					if sample.challenge {
						header.Set("Cf-Mitigated", "challenge")
					}
					return &http.Response{StatusCode: sample.status, Header: header, Body: io.NopCloser(body)}, nil
				})}}
			var err error
			if sample.operation == "submit" {
				_, err = a.SubmitRedemption(context.Background(), "remote-session-secret", "recharge-secret", "idempotency-secret", secret)
			} else {
				_, err = a.RedemptionStatus(context.Background(), "remote-session-secret", "recharge-secret")
			}
			if !errors.Is(err, contract.ErrUnavailable) {
				t.Fatalf("public error mapping changed: %v", err)
			}
			logs := entries.FilterMessage("corouter_redemption_failed").All()
			if len(logs) != 1 {
				t.Fatalf("expected one diagnostic, got %d", len(logs))
			}
			if logs[0].Level != zap.ErrorLevel {
				t.Fatalf("expected error level, got %v", logs[0].Level)
			}
			fields := logs[0].ContextMap()
			if fields["operation"] != sample.operation || fields["reason"] != sample.reason || fields["timeout"] != sample.timeout {
				t.Fatalf("incorrect diagnostic: %v", fields)
			}
			if sample.codeKnown && fields["upstream_code"] != int64(sample.code) {
				t.Fatalf("missing upstream business code: %v", fields)
			}
			if !sample.codeKnown && fields["upstream_code"] != nil {
				t.Fatalf("reported an unknown business code: %v", fields)
			}
			if strings.HasPrefix(sample.reason, "missing_") {
				if fields["upstream_http_status"] != nil {
					t.Fatalf("reported an unknown HTTP status: %v", fields)
				}
			} else if !sample.transportError {
				if fields["upstream_http_status"] != int64(sample.status) || fields["cloudflare_challenge"] != sample.challenge {
					t.Fatalf("incorrect HTTP diagnostic: %v", fields)
				}
			}
			encoded, _ := json.Marshal(fields)
			for _, sensitive := range []string{secret, "partner-secret", "recharge-secret", "idempotency-secret", "remote-session-secret"} {
				if strings.Contains(string(encoded), sensitive) || strings.Contains(err.Error(), sensitive) {
					t.Fatal("diagnostic or public error exposed credentials")
				}
			}
		})
	}
}

func TestCorouterRedemptionLogsFailedProgressWithoutChangingResults(t *testing.T) {
	for _, operation := range []string{"submit", "status"} {
		t.Run(operation, func(t *testing.T) {
			core, entries := observer.New(zap.ErrorLevel)
			previous := logger.L
			logger.L = zap.New(core)
			t.Cleanup(func() { logger.L = previous })
			a := &CorouterAdapter{baseURL: "https://provider.example", client: &http.Client{Transport: redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"order_no":"RC1","status":"failed","message":"provider-message-secret"}}`))}, nil
			})}}
			var progress *contract.Progress
			var err error
			if operation == "submit" {
				progress, err = a.SubmitRedemption(context.Background(), "session", "token", "key", "credential")
			} else {
				progress, err = a.RedemptionStatus(context.Background(), "session", "token")
			}
			if err != nil || progress.Status != "failed" || progress.OrderNo != "RC1" || progress.Message != "provider-message-secret" {
				t.Fatalf("failed progress changed: %v %v", progress, err)
			}
			logs := entries.FilterMessage("corouter_redemption_failed").All()
			if len(logs) != 1 || logs[0].Level != zap.ErrorLevel {
				t.Fatalf("expected one error diagnostic, got %v", logs)
			}
			fields := logs[0].ContextMap()
			if fields["operation"] != operation || fields["reason"] != "recharge_failed" {
				t.Fatalf("incorrect failure diagnostic: %v", fields)
			}
			encoded, _ := json.Marshal(fields)
			if strings.Contains(string(encoded), "provider-message-secret") {
				t.Fatal("diagnostic exposed provider message")
			}
		})
	}
}

func TestCorouterRedemptionDiagnosticsIgnoreSuccessAndOtherOperations(t *testing.T) {
	core, entries := observer.New(zap.WarnLevel)
	previous := logger.L
	logger.L = zap.New(core)
	t.Cleanup(func() { logger.L = previous })
	a := &CorouterAdapter{baseURL: "https://provider.example", client: &http.Client{Transport: redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"order_no":"RC1","status":"pending","message":"信用卡额度不足"}}`))}, nil
	})}}
	if _, err := a.SubmitRedemption(context.Background(), "session", "token", "key", "credential"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RedemptionStatus(context.Background(), "session", "token"); err != nil {
		t.Fatal(err)
	}
	a.client.Transport = redemptionRoundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("secret")
	})
	var data any
	if err := a.request(context.Background(), http.MethodPost, "/card-keys", nil, &data); err == nil {
		t.Fatal("purchase error was ignored")
	}
	if entries.Len() != 0 {
		t.Fatalf("unexpected redemption diagnostic: %v", entries.All())
	}
}
