package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/logger"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/gptregion"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const gptAPIProtocolVersion = "gpt-api-v1"

type GPTAPIAdapter struct {
	connectionID   uint
	connectionName string
	baseURL        string
	apiKey         string
	client         *http.Client
}

type gptAPIError struct {
	statusCode int
	code       string
	message    string
}

func (e *gptAPIError) Error() string {
	if e.code == "" {
		return fmt.Sprintf("GPT API returned HTTP %d", e.statusCode)
	}
	return fmt.Sprintf("GPT API returned HTTP %d (%s)", e.statusCode, e.code)
}

func NewGPTAPIAdapter(conn *siteconnectiondomain.Connection) *GPTAPIAdapter {
	return &GPTAPIAdapter{
		connectionID:   conn.ID,
		connectionName: conn.Name,
		baseURL:        strings.TrimRight(conn.BaseURL, "/"),
		apiKey:         strings.TrimSpace(conn.ApiKey),
		client:         &http.Client{Timeout: 45 * time.Second},
	}
}

func (a *GPTAPIAdapter) Ping(ctx context.Context) (*PingResult, error) {
	var response struct {
		OK      bool        `json:"ok"`
		Balance interface{} `json:"balance"`
		User    struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		} `json:"user"`
	}
	if err := a.doRequest(ctx, http.MethodGet, "/api/v1/account", nil, &response); err != nil {
		return nil, err
	}
	if !response.OK {
		logger.Warnw("gpt_api_account_check_failed", "connection_id", a.connectionID)
		return nil, errors.New("gpt api account check failed")
	}
	if response.Balance == nil || response.User.ID == "" {
		logger.Warnw("gpt_api_account_incomplete", "connection_id", a.connectionID, "has_balance", response.Balance != nil, "has_user_id", response.User.ID != "")
	}
	balance := fmt.Sprint(response.Balance)
	return &PingResult{
		SiteName:        "GPT API",
		ProtocolVersion: gptAPIProtocolVersion,
		Balance:         balance,
		Currency:        "POINTS",
		MemberLevel: map[string]interface{}{
			"user_id": response.User.ID,
			"email":   response.User.Email,
			"name":    response.User.Name,
		},
	}, nil
}

func (a *GPTAPIAdapter) ListCategories(context.Context) (*CategoryListResult, error) {
	return &CategoryListResult{Supported: false, Categories: []UpstreamCategory{}}, nil
}

func (a *GPTAPIAdapter) ListProducts(context.Context, ListProductsOpts) (*ProductListResult, error) {
	return &ProductListResult{Items: []UpstreamProduct{}, Page: 1}, nil
}

func (a *GPTAPIAdapter) GetProduct(context.Context, uint) (*UpstreamProduct, error) {
	return nil, ErrUpstreamProductUnavailable
}

func (a *GPTAPIAdapter) CreateOrder(ctx context.Context, req CreateUpstreamOrderReq) (*CreateUpstreamOrderResp, error) {
	planID, regionCode, currency := strings.TrimSpace(req.GPTPlanID), req.GPTRegion, req.GPTCurrency
	if planID == "" || currency == "" || gptregion.Currency(regionCode) != currency {
		return &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "invalid SKU snapshot"}, nil
	}
	payload := map[string]interface{}{"planId": planID, "regionCode": regionCode, "currency": currency}
	copyGPTOrderFields(payload, req.ManualFormData)

	var response map[string]interface{}
	if err := a.doRequest(ctx, http.MethodPost, "/api/v1/subscribe", payload, &response, "trace_id", req.TraceID, "downstream_order_no", req.DownstreamOrderNo, "sku_id", req.SKUID, "quantity", req.Quantity, "plan_id", planID, "merchant_card_id", req.MerchantCardID, "merchant_card_last4", req.MerchantCardLast4); err != nil {
		var apiErr *gptAPIError
		if errors.As(err, &apiErr) {
			status := apiErr.statusCode
			if status >= 200 && status < 300 {
				status = http.StatusBadRequest
			}
			if status == http.StatusRequestTimeout || status >= 500 {
				return nil, err
			}
			reason := apiErr.code
			if apiErr.message != "" && apiErr.message != "[redacted]" && apiErr.message != reason {
				reason = strings.TrimSpace(reason + " " + apiErr.message)
			}
			return &CreateUpstreamOrderResp{OK: false, ErrorCode: mapGPTAPIErrorCode(apiErr.code, status), ErrorMessage: reason}, nil
		}
		return nil, err
	}
	taskID := firstString(response, "task_id", "taskId", "order_id", "orderId", "id")
	taskResponse := response
	for _, key := range []string{"task", "data", "order"} {
		if nested, ok := response[key].(map[string]interface{}); ok {
			if taskID == "" {
				taskID = firstString(nested, "task_id", "taskId", "order_id", "orderId", "id")
			}
			if key == "task" || firstString(nested, "status", "amountMinor", "currency") != "" {
				taskResponse = nested
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(firstString(taskResponse, "status", "state"))) {
	case "failed", "cancelled", "canceled", "expired":
		return &CreateUpstreamOrderResp{OrderNo: taskID, ErrorCode: "subscription_failed", ErrorMessage: gptFailureReason(taskResponse, a.apiKey)}, nil
	}
	if taskID == "" {
		logger.Warnw("gpt_api_missing_task_id", "trace_id", req.TraceID, "response_fields", gptFields(response))
		return nil, errors.New("GPT API response did not include task_id")
	}
	logger.Infow("gpt_api_order_created", "task_id", taskID, "plan_id", planID, "downstream_order_no", req.DownstreamOrderNo)
	return &CreateUpstreamOrderResp{OK: true, OrderNo: taskID, Status: firstString(taskResponse, "status"), Amount: firstString(taskResponse, "amount", "price"), AmountMinor: firstString(taskResponse, "amountMinor", "amount_minor"), Currency: firstString(taskResponse, "currency")}, nil
}

func (a *GPTAPIAdapter) GetOrder(ctx context.Context, orderID uint) (*UpstreamOrderDetail, error) {
	return nil, fmt.Errorf("gpt api requires string task ID, received numeric ID %d", orderID)
}

func (a *GPTAPIAdapter) GetOrderByNo(ctx context.Context, orderNo string) (*UpstreamOrderDetail, error) {
	if strings.TrimSpace(orderNo) == "" {
		return nil, errors.New("gpt api task ID is empty")
	}
	var response map[string]interface{}
	if err := a.doRequest(ctx, http.MethodGet, "/api/v1/orders/"+url.PathEscape(orderNo), nil, &response, "task_id", orderNo); err != nil {
		return nil, err
	}
	task := response
	if nested, ok := response["task"].(map[string]interface{}); ok {
		task = nested
	}
	status := strings.ToLower(strings.TrimSpace(firstString(task, "status", "state")))
	detail := &UpstreamOrderDetail{OrderNo: orderNo, Status: status, Amount: firstString(task, "amount", "price"), AmountMinor: firstString(task, "amountMinor", "amount_minor"), Currency: firstString(task, "currency")}
	if status == "succeeded" || status == "success" || status == "completed" {
		detail.Status = "completed"
		detail.Fulfillment = &UpstreamFulfillment{
			Type: "upstream", Status: "delivered", Payload: fmt.Sprintf("GPT subscription completed, task ID: %s", orderNo),
			DeliveryData: sanitizeJSONMap(task), DeliveredAt: timePtr(time.Now()),
		}
	}
	if status == "failed" || status == "cancelled" || status == "canceled" || status == "expired" {
		detail.Status = "canceled"
		detail.FailureReason = gptFailureReason(task, a.apiKey)
	}
	diagnosticSummary := nestedString(task, "diagnostic", "summary")
	fields := []any{"task_id", orderNo, "raw_status", gptLabel(status), "mapped_status", gptLabel(detail.Status), "diagnostic_code", gptLabel(nestedString(task, "diagnostic", "code")), "has_diagnostic_summary", strings.TrimSpace(diagnosticSummary) != ""}
	if detail.Fulfillment == nil && detail.Status != "canceled" && status != "queued" && status != "processing" && status != "pending" {
		logger.Warnw("gpt_api_unrecognized_order_status", fields...)
	} else {
		logger.Infow("gpt_api_order_status", fields...)
	}
	return detail, nil
}

func gptFailureReason(task map[string]any, apiKey string) string {
	code := firstString(task, "errorCode", "error_code")
	if code == "" {
		code = nestedString(task, "diagnostic", "code")
	}
	if code == "" {
		code = nestedString(task, "error", "code")
	}
	message := firstString(task, "errorMessage", "error_message", "message")
	if message == "" {
		message = nestedString(task, "diagnostic", "summary")
	}
	if message == "" {
		message = nestedString(task, "error", "message")
	}
	if message == "" {
		message, _ = task["error"].(string)
	}
	return sanitizeGPTUpstreamMessage(strings.TrimSpace(code+" "+message), apiKey, task)
}

func (a *GPTAPIAdapter) CancelOrder(context.Context, uint) error {
	return fmt.Errorf("gpt api does not document order cancellation: %w", ErrUpstreamCancelNotAllowed)
}

func (a *GPTAPIAdapter) CancelOrderByNo(context.Context, string) error {
	return fmt.Errorf("gpt api does not document order cancellation: %w", ErrUpstreamCancelNotAllowed)
}

func (a *GPTAPIAdapter) DownloadImage(context.Context, string) (string, error) {
	return "", errors.New("gpt api does not provide product images")
}

func (a *GPTAPIAdapter) doRequest(ctx context.Context, method, requestPath string, body map[string]any, result any, fields ...any) (err error) {
	start := time.Now()
	operation, _, _ := strings.Cut(strings.TrimPrefix(requestPath, "/api/v1/"), "/")
	log := logger.SW("connection_id", a.connectionID, "operation", operation, "method", method, "has_api_key", a.apiKey != "")
	if body != nil {
		log = log.With("request_fields", gptFields(body), "request_payload", sanitizeGPTPayload(body, a.apiKey), "request_diagnostics", gptRequestDiagnostics(body), "has_card_key", body["cardKey"] != nil, "has_proxy", body["proxy"] != nil, "has_card", body["card"] != nil)
	}
	stage := "marshal"
	var requestPayload []byte
	if body != nil {
		requestPayload, _ = json.Marshal(sanitizeGPTPayload(body, a.apiKey))
	}
	var responseStatus int
	var responseHeaders string
	var responseBody string
	var merchantCardID uint
	var merchantCardLast4 string
	for i := 0; i+1 < len(fields); i += 2 {
		key, ok := fields[i].(string)
		if !ok {
			continue
		}
		switch key {
		case "merchant_card_id":
			merchantCardID, _ = fields[i+1].(uint)
		case "merchant_card_last4":
			merchantCardLast4, _ = fields[i+1].(string)
		}
		log = log.With(key, fields[i+1])
	}
	defer func() {
		elapsed := time.Since(start).Milliseconds()
		requestHeaders, _ := json.Marshal(map[string][]string{"Accept": {"application/json"}, "Content-Type": {"application/json"}})
		if body == nil {
			requestHeaders, _ = json.Marshal(map[string][]string{"Accept": {"application/json"}})
		}
		observeRequest(RequestLog{Method: method, URL: a.baseURL + requestPath, RequestHeaders: string(requestHeaders), RequestBody: string(requestPayload), StatusCode: responseStatus, ResponseHeaders: responseHeaders, ResponseBody: responseBody, DurationMS: elapsed, Attempt: 1, Error: errorString(err), ConnectionID: a.connectionID, ConnectionName: a.connectionName, Protocol: "gpt-api", MerchantCardID: merchantCardID, MerchantCardLast4: merchantCardLast4})
		if err != nil {
			cause := err
			for errors.Unwrap(cause) != nil {
				cause = errors.Unwrap(cause)
			}
			log.Warnw("gpt_api_request_failed", "stage", stage, "elapsed_ms", elapsed, "error_type", fmt.Sprintf("%T", cause), "timeout", errors.Is(err, context.DeadlineExceeded))
		} else {
			log.Infow("gpt_api_request_completed", "elapsed_ms", elapsed)
		}
	}()

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal GPT API request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}
	stage = "build"
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+requestPath, bodyReader)
	if err != nil {
		return fmt.Errorf("create GPT API request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if a.apiKey != "" {
		req.Header.Set("X-API-Key", a.apiKey)
		req.Header.Set("Authorization", "Bearer "+a.apiKey)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	stage = "send"
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("send GPT API request: %w", err)
	}
	defer resp.Body.Close()
	stage = "read"
	responseStatus = resp.StatusCode
	responseHeaderBytes, _ := json.Marshal(resp.Header)
	responseHeaders = string(responseHeaderBytes)
	log = log.With("http_status", resp.StatusCode, "protocol", resp.Proto, "cf_ray", gptLabel(resp.Header.Get("CF-Ray")))
	data, err := io.ReadAll(resp.Body)

	if err != nil {
		return fmt.Errorf("read GPT API response: %w", err)
	}
	stage = "decode"
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decodeErr := decoder.Decode(&payload)
	if decodeErr == nil && payload != nil {
		sanitized := sanitizeGPTPayload(payload, a.apiKey, body)
		safeResponse, _ := json.Marshal(sanitized)
		responseBody = string(safeResponse)
		log = log.With("response_payload", sanitized)
	} else if len(data) > 0 {
		log = log.With("response_payload", sanitizeGPTUpstreamMessage(string(data), a.apiKey, body))
	}
	log = log.With("response_bytes", len(data), "response_fields", gptFields(payload), "json_object", decodeErr == nil && payload != nil)
	ok, hasOK := payload["ok"].(bool)
	if hasOK {
		log = log.With("ok", ok)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (hasOK && !ok) {
		stage = "upstream"
		code := firstString(payload, "errorCode", "error_code", "code")
		if code == "" {
			code = nestedString(payload, "error", "code")
		}
		errorText, _ := payload["error"].(string)
		message := errorText
		if message == "" {
			message = firstString(payload, "errorMessage", "error_message", "message")
		}
		if message == "" {
			message = nestedString(payload, "error", "message")
		}
		// 上游可能在错误消息中回显凭证，只保留已知原因和短错误码。
		if code == "" && message == "Session 不是合法 JSON" {
			code = "invalid_session_json"
		} else if code == "" && gptIdentifier.MatchString(errorText) && strings.Contains(errorText, "_") {
			code = errorText
		}
		if !gptIdentifier.MatchString(code) || (a.apiKey != "" && strings.Contains(code, a.apiKey)) {
			code = ""
		}
		safeMessage := sanitizeGPTUpstreamMessage(message, a.apiKey, body)
		log = log.With("code", code, "has_message", message != "", "upstream_message", safeMessage)
		return &gptAPIError{statusCode: resp.StatusCode, code: code, message: safeMessage}
	}
	if decodeErr != nil && len(data) > 0 {
		return fmt.Errorf("decode GPT API response: %w", decodeErr)
	}
	if payload == nil || (!hasOK && operation == "account") {
		log.Warnw("gpt_api_response_incomplete")
	}
	if dest, ok := result.(*map[string]any); ok {
		*dest = payload
	} else if len(data) > 0 {
		if err := json.Unmarshal(data, result); err != nil {
			return fmt.Errorf("decode GPT API response: %w", err)
		}
	}
	return nil
}

// gptRequestDiagnostics records only fields needed to diagnose upstream validation.
// Full card, session, proxy, and credential values remain redacted.
func gptRequestDiagnostics(body map[string]any) map[string]any {
	diagnostics := map[string]any{}
	diagnostics["region_code"] = firstString(body, "regionCode", "region_code")
	diagnostics["currency"] = firstString(body, "currency")
	if card, ok := body["card"].(map[string]any); ok {
		number := firstString(card, "number", "cardNumber")
		diagnostics["card_present"] = true
		diagnostics["card_last4"] = ""
		if len(number) >= 4 {
			diagnostics["card_last4"] = number[len(number)-4:]
		}
		diagnostics["card_has_cvc"] = strings.TrimSpace(firstString(card, "cvc", "cvv")) != ""
	} else {
		diagnostics["card_present"] = false
	}
	if session, ok := body["session"].(map[string]any); ok {
		keys := make([]string, 0, len(session))
		for key := range session {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		diagnostics["session_keys"] = keys
	}
	return diagnostics
}

func sanitizeGPTUpstreamMessage(message, apiKey string, requestBody map[string]any) string {
	secrets := make([]string, 0)
	if apiKey != "" {
		secrets = append(secrets, apiKey)
	}
	collectGPTRequestSecrets(requestBody, false, &secrets)
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	for _, secret := range secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[redacted]")
		}
	}
	message = regexp.MustCompile(`(?i)secret[-_][A-Za-z0-9._-]+`).ReplaceAllString(message, "[redacted]")
	message = regexp.MustCompile(`\b(?:[0-9][ -]?){13,19}\b`).ReplaceAllString(message, "[redacted]")
	const maxMessageRunes = 256
	runes := []rune(strings.TrimSpace(message))
	if len(runes) > maxMessageRunes {
		message = string(runes[:maxMessageRunes]) + "…"
	} else {
		message = string(runes)
	}
	return message
}

func collectGPTRequestSecrets(value any, sensitive bool, secrets *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			lower := strings.ToLower(key)
			childSensitive := sensitive || strings.Contains(lower, "session") || strings.Contains(lower, "card") ||
				strings.Contains(lower, "proxy") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") ||
				strings.Contains(lower, "password") || strings.Contains(lower, "authorization") || lower == "cvc" || lower == "number"
			collectGPTRequestSecrets(child, childSensitive, secrets)
		}
	case []any:
		for _, child := range typed {
			collectGPTRequestSecrets(child, sensitive, secrets)
		}
	case string:
		if sensitive && typed != "" {
			*secrets = append(*secrets, typed)
		}
	case json.Number:
		if sensitive && typed.String() != "" {
			*secrets = append(*secrets, typed.String())
		}
	case float64, int, int64, uint64:
		if sensitive {
			*secrets = append(*secrets, fmt.Sprint(typed))
		}
	}
}

func mapGPTAPIErrorCode(code string, statusCode int) string {
	normalized := strings.ToLower(strings.TrimSpace(code))
	if normalized != "" {
		switch normalized {
		case "invalid_session_json", "invalid_order_fields", "invalid_proxy", "invalid_totp_secret", "invalid_three_ds_action", "region_confirm_mismatch":
			return "invalid_request"
		case "api_key_required", "invalid_api_key":
			return "unauthorized"
		case "insufficient_credits":
			return "insufficient_balance"
		case "api_rate_limited":
			return "rate_limited"
		case "request_blocked", "ip_temp_banned":
			return "upstream_blocked"
		default:
			return normalized
		}
	}
	switch statusCode {
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusBadRequest:
		return "invalid_request"
	default:
		return fmt.Sprintf("http_%d", statusCode)
	}
}

func copyGPTOrderFields(payload map[string]interface{}, form jsonmap.JSON) {
	for _, key := range []string{"session", "card", "proxy"} {
		if value, ok := form[key]; ok && value != nil {
			payload[key] = normalizeGPTJSONField(key, value)
		}
	}
	for _, key := range []string{"session_json", "card_key", "proxy"} {
		if value, ok := form[key]; ok && value != nil {
			switch key {
			case "session_json":
				payload["session"] = normalizeGPTJSONField("session", value)
			case "card_key":
				// The upstream contract names this credential field cardKey.
				payload["cardKey"] = value
			case "proxy":
				payload[key] = value
			}
		}
	}
}

// normalizeGPTJSONField keeps the existing text-based manual form compatible
// with the GPT API fields that expect JSON objects. Invalid JSON is kept as-is
// so the upstream response can identify the precise validation error.
func normalizeGPTJSONField(field string, value interface{}) interface{} {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" || (field != "session" && field != "card") {
		return value
	}

	var decoded interface{}
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		logger.Warnw("gpt_api_manual_field_json_invalid", "field", field, "error_type", fmt.Sprintf("%T", err))
		return value
	}
	return decoded
}

func firstString(values map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				return text
			}
			if value != nil {
				return fmt.Sprint(value)
			}
		}
	}
	return ""
}

func nestedString(values map[string]interface{}, parent, key string) string {
	nested, ok := values[parent].(map[string]interface{})
	if !ok {
		return ""
	}
	return firstString(nested, key)
}

var gptIdentifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func gptLabel(s string) string {
	if s == "" || gptIdentifier.MatchString(s) {
		return s
	}
	return "[redacted]"
}

// gptFields records every field path and its type. Values are deliberately
// omitted here because request and response payloads may contain credentials.
func gptFields(values map[string]any) map[string]string {
	fields := make(map[string]string)
	var visit func(string, any)
	visit = func(path string, value any) {
		fields[path] = fmt.Sprintf("%T", value)
		switch typed := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(typed))
			for key := range typed {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				visit(path+"."+gptLabel(key), typed[key])
			}
		case []any:
			for index, child := range typed {
				visit(fmt.Sprintf("%s[%d]", path, index), child)
			}
		}
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		visit(gptLabel(key), values[key])
	}
	return fields
}

func sanitizeJSONMap(values map[string]interface{}) jsonmap.JSON {
	sanitized, _ := sanitizeGPTPayload(values).(map[string]any)
	return jsonmap.JSON(sanitized)
}

func sanitizeGPTPayload(value any, context ...any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "[unserializable]"
	}
	var normalized any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return "[unserializable]"
	}
	secrets := make([]string, 0)
	var requestBody map[string]any
	for _, item := range context {
		switch typed := item.(type) {
		case string:
			if typed != "" {
				secrets = append(secrets, typed)
			}
		case map[string]any:
			requestBody = typed
		}
	}
	collectGPTRequestSecrets(requestBody, false, &secrets)
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	return sanitizeGPTValue(normalized, false, secrets)
}

func sanitizeGPTValue(value any, sensitive bool, secrets []string) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, child := range typed {
			lower := strings.ToLower(key)
			childSensitive := sensitive || strings.Contains(lower, "session") || strings.Contains(lower, "card") ||
				strings.Contains(lower, "proxy") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") ||
				strings.Contains(lower, "password") || strings.Contains(lower, "authorization") || strings.Contains(lower, "api_key") ||
				lower == "cvc" || lower == "number" || lower == "user" || lower == "diagnostic" || lower == "email" || lower == "extra" || lower == "summary"
			if childSensitive {
				result[key] = "[redacted]"
			} else {
				result[key] = sanitizeGPTValue(child, false, secrets)
			}
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for i, child := range typed {
			result[i] = sanitizeGPTValue(child, sensitive, secrets)
		}
		return result
	default:
		if sensitive {
			return "[redacted]"
		}
		if text, ok := value.(string); ok {
			for _, secret := range secrets {
				if secret != "" {
					text = strings.ReplaceAll(text, secret, "[redacted]")
				}
			}
			return text
		}
		return value
	}
}

func timePtr(value time.Time) *time.Time { return &value }
