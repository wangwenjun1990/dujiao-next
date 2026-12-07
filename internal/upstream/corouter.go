package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// CorouterAdapter issues subscription keys and optionally redeems purchased keys.
// ApiKey selects a payment region; ApiSecret holds the server-side bearer token.
type CorouterAdapter struct {
	baseURL, region, token string
	client                 *http.Client
}

func NewCorouterAdapter(conn *siteconnectiondomain.Connection) (*CorouterAdapter, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(conn.BaseURL), "/"))
	region := strings.ToUpper(strings.TrimSpace(conn.ApiKey))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/api/v1/partner-api") || len(region) != 2 || region[0] < 'A' || region[0] > 'Z' || region[1] < 'A' || region[1] > 'Z' ||
		strings.TrimSpace(conn.ApiSecret) == "" || strings.ContainsAny(conn.ApiSecret, "\r\n") {
		return nil, errors.New("invalid corouter connection: HTTPS origin, payment region and API token required")
	}
	return &CorouterAdapter{
		baseURL: "https://" + u.Host + "/api/v1/partner-api", region: region, token: strings.TrimSpace(conn.ApiSecret),
		client: &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

// Card-key generation has no documented idempotency guarantee. The caller must
// durably claim a submission before calling CreateOrder and never replay it blindly.
func (*CorouterAdapter) NonIdempotentSubmission() bool { return true }

type corouterRegion struct {
	Code     string `json:"code"`
	Currency string `json:"currency_code"`
	Exponent int32  `json:"currency_exponent"`
	Enabled  bool   `json:"is_enabled"`
}

type corouterOffering struct {
	ID       string `json:"offering_id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Platform string `json:"platform_code"`
	Region   string `json:"region_code"`
	Currency string `json:"currency"`
	Total    *int64 `json:"total_minor"`
	Enabled  bool   `json:"enabled"`
}

type corouterAPIError struct{ status, code int }

func (e *corouterAPIError) Error() string {
	// Remote messages can contain complete keys or credentials. Never return them.
	return fmt.Sprintf("corouter API rejected request (HTTP %d, code %d)", e.status, e.code)
}

func (a *CorouterAdapter) request(ctx context.Context, method, path string, body, out any) error {
	return a.requestWithHeaders(ctx, method, path, body, out, nil)
}

func (a *CorouterAdapter) requestWithHeaders(ctx context.Context, method, path string, body, out any, headers map[string]string) error {
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			logCorouterRedemptionFailure(path, "invalid_request", nil, nil, false)
			return errors.New("invalid corouter request")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		logCorouterRedemptionFailure(path, "invalid_request", nil, nil, false)
		return errors.New("invalid corouter request")
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Accept", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := a.client.Do(req)
	if err != nil {
		var netErr net.Error
		timedOut := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
		logCorouterRedemptionFailure(path, "request_failed", nil, nil, timedOut)
		return errors.New("corouter request outcome unknown; inspect provider card keys before retrying")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 {
		logCorouterRedemptionFailure(path, "invalid_response_body", response, nil, false)
		return errors.New("invalid corouter response; outcome may be unknown")
	}
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Code == nil {
		logCorouterRedemptionFailure(path, "invalid_envelope", response, nil, false)
		return errors.New("invalid corouter response; outcome may be unknown")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || *envelope.Code != 0 {
		logCorouterRedemptionFailure(path, "api_rejected", response, envelope.Code, false)
		return &corouterAPIError{status: response.StatusCode, code: *envelope.Code}
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, out) != nil {
		logCorouterRedemptionFailure(path, "invalid_response_data", response, envelope.Code, false)
		return errors.New("invalid corouter response data; outcome may be unknown")
	}
	return nil
}

func (a *CorouterAdapter) paymentRegion(ctx context.Context) (*corouterRegion, error) {
	var regions []corouterRegion
	if err := a.request(ctx, http.MethodGet, "/payment-regions", nil, &regions); err != nil {
		return nil, err
	}
	for _, r := range regions {
		if r.Code == a.region && r.Enabled && r.Currency != "" && r.Exponent >= 0 && r.Exponent <= 4 {
			return &r, nil
		}
	}
	return nil, errors.New("corouter payment region unavailable")
}

func (a *CorouterAdapter) Ping(ctx context.Context) (*PingResult, error) {
	r, err := a.paymentRegion(ctx)
	if err != nil {
		return nil, err
	}
	return &PingResult{SiteName: "Corouter / " + r.Code, ProtocolVersion: "corouter", Currency: r.Currency}, nil
}

func (*CorouterAdapter) ListCategories(context.Context) (*CategoryListResult, error) {
	return &CategoryListResult{Supported: false, Categories: []UpstreamCategory{}}, nil
}

// Stable 32-bit IDs are exactly representable in browser numbers. Collisions are
// detected when reading the catalog; a UUID remains the authoritative offering ID.
func corouterOfferingID(id string) uint {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return uint(h.Sum32()) + 1
}

func (a *CorouterAdapter) catalog(ctx context.Context) ([]corouterOffering, *corouterRegion, error) {
	r, err := a.paymentRegion(ctx)
	if err != nil {
		return nil, nil, err
	}
	var offerings []corouterOffering
	if err := a.request(ctx, http.MethodGet, "/plan-offerings?region_code="+url.QueryEscape(a.region), nil, &offerings); err != nil {
		return nil, nil, err
	}
	seen := map[uint]bool{}
	filtered := make([]corouterOffering, 0, len(offerings))
	for _, o := range offerings {
		if !o.Enabled || !supportedCorouterOffering(o) {
			continue
		}
		if _, err := uuid.Parse(o.ID); err != nil || o.Region != r.Code || o.Currency != r.Currency || o.Total == nil || *o.Total <= 0 {
			return nil, nil, errors.New("invalid corouter subscription offering")
		}
		id := corouterOfferingID(o.ID)
		if seen[id] {
			return nil, nil, errors.New("duplicate corouter offering identity")
		}
		seen[id] = true
		filtered = append(filtered, o)
	}
	return filtered, r, nil
}

func supportedCorouterOffering(o corouterOffering) bool {
	platform := strings.ToLower(strings.TrimSpace(o.Platform))
	code := strings.ToLower(strings.TrimSpace(o.Code))
	if platform != "chatgpt" && platform != "claude" {
		return false
	}
	return strings.HasPrefix(code, platform+"_") && strings.HasSuffix(code, "_monthly")
}

func corouterProduct(o corouterOffering, r *corouterRegion) UpstreamProduct {
	id := corouterOfferingID(o.ID)
	price := decimal.New(*o.Total, -r.Exponent).StringFixed(2)
	name := o.Name + " / " + o.Region
	return UpstreamProduct{ID: id, Slug: "corouter-" + o.ID, Title: jsonmap.JSON{"zh-CN": name, "zh-TW": name, "en-US": name}, PriceAmount: price,
		Currency: o.Currency, FulfillmentType: "auto", IsActive: true,
		SKUs: []UpstreamSKU{{ID: id, SKUCode: o.ID, PriceAmount: price, StockStatus: "in_stock", StockQuantity: -1, IsActive: true}}}
}

func (a *CorouterAdapter) ListProducts(ctx context.Context, opts ListProductsOpts) (*ProductListResult, error) {
	offerings, r, err := a.catalog(ctx)
	if err != nil {
		return nil, err
	}
	result := &ProductListResult{Total: len(offerings), Items: []UpstreamProduct{}}
	page, size := opts.Page, opts.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	start := (page - 1) * size
	if start < 0 || start >= len(offerings) {
		return result, nil
	}
	for _, o := range offerings[start:min(start+size, len(offerings))] {
		result.Items = append(result.Items, corouterProduct(o, r))
	}
	return result, nil
}

func (a *CorouterAdapter) GetProduct(ctx context.Context, id uint) (*UpstreamProduct, error) {
	offerings, r, err := a.catalog(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range offerings {
		if corouterOfferingID(o.ID) == id {
			p := corouterProduct(o, r)
			return &p, nil
		}
	}
	return nil, ErrUpstreamProductUnavailable
}

func (a *CorouterAdapter) CreateOrder(ctx context.Context, req CreateUpstreamOrderReq) (*CreateUpstreamOrderResp, error) {
	if req.Quantity < 1 || req.Quantity > 50 || req.DownstreamOrderNo == "" {
		return &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "corouter quantity must be between 1 and 50"}, nil
	}
	offerings, r, err := a.catalog(ctx)
	if err != nil {
		return nil, err
	}
	var chosen *corouterOffering
	for i := range offerings {
		if corouterOfferingID(offerings[i].ID) == req.SKUID {
			chosen = &offerings[i]
			break
		}
	}
	if chosen == nil {
		return &CreateUpstreamOrderResp{ErrorCode: "product_unavailable", ErrorMessage: "corouter offering unavailable"}, nil
	}
	var result struct {
		Quantity int `json:"quantity"`
		Keys     []struct {
			ID     string           `json:"id"`
			Code   string           `json:"code"`
			Type   string           `json:"type"`
			Status string           `json:"status"`
			Plan   corouterOffering `json:"plan"`
		} `json:"keys"`
	}
	err = a.request(ctx, http.MethodPost, "/card-keys", map[string]any{"offering_id": chosen.ID, "quantity": req.Quantity}, &result)
	if err != nil {
		var api *corouterAPIError
		if errors.As(err, &api) && api.status >= 400 && api.status < 500 && api.status != 408 && api.code != 0 {
			return &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: api.Error()}, nil
		}
		return nil, err
	}
	if result.Quantity != req.Quantity || len(result.Keys) != req.Quantity {
		return nil, errors.New("corouter generated quantity mismatch; manual review required")
	}
	codes, ids := map[string]bool{}, map[string]bool{}
	lines := make([]string, 0, len(result.Keys)+1)
	for _, k := range result.Keys {
		if _, err := uuid.Parse(k.ID); err != nil || k.Code == "" || strings.ContainsAny(k.Code, "\r\n") || k.Type != "subscription" || k.Status != "unused" || k.Plan.ID != chosen.ID || codes[k.Code] || ids[k.ID] {
			return nil, errors.New("invalid corouter generated key; manual review required")
		}
		codes[k.Code], ids[k.ID] = true, true
		lines = append(lines, k.Code)
	}
	if chosen.Platform != "chatgpt" {
		origin, _ := url.Parse(a.baseURL)
		lines = append(lines, origin.Scheme+"://"+origin.Host+"/")
	}
	now := time.Now()
	return &CreateUpstreamOrderResp{OK: true, OrderNo: result.Keys[0].ID, Status: "delivered",
		Amount: decimal.New(*chosen.Total, -r.Exponent).Mul(decimal.NewFromInt(int64(req.Quantity))).StringFixed(2), Currency: r.Currency,
		Fulfillment: &UpstreamFulfillment{Type: "auto", Status: "delivered", Payload: strings.Join(lines, "\n"), DeliveredAt: &now}}, nil
}

func (*CorouterAdapter) GetOrder(context.Context, uint) (*UpstreamOrderDetail, error) {
	return nil, errors.New("corouter keys are delivered inline; inspect the saved procurement payload")
}

func (*CorouterAdapter) CancelOrder(context.Context, uint) error { return ErrUpstreamCancelNotAllowed }

func (*CorouterAdapter) DownloadImage(context.Context, string) (string, error) {
	return "", errors.New("corouter catalog has no images")
}
