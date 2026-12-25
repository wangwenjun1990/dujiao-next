package contract

import (
	"context"
	"time"

	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type ListFilter struct {
	ConnectionID    uint
	Status          string
	LocalOrderNo    string
	UpstreamOrderNo string
	CreatedFrom     *time.Time
	CreatedTo       *time.Time
	Page            int
	PageSize        int
}

type Fulfillment struct {
	// 轮询取得的结算信息，仅供采购模块处理终态。
	Amount, AmountMinor, Currency, FailureReason string `json:"-"`
	Type                                         string
	Status                                       string
	Payload                                      string
	DeliveryData                                 jsonmap.JSON
	DeliveredAt                                  *time.Time
}

type CreateOrderRequest struct {
	SKUID                             uint
	Quantity                          int
	GPTPlanID, GPTRegion, GPTCurrency string
	ManualFormData                    jsonmap.JSON
	MerchantCardID                    uint
	MerchantCardLast4                 string

	DownstreamOrderNo string
	TraceID           string
	CallbackURL       string
}

type CreateOrderResult struct {
	OK           bool
	OrderID      uint
	OrderNo      string
	Status       string
	Amount       string
	AmountMinor  string
	Currency     string
	ErrorCode    string
	ErrorMessage string
}

type UpstreamOrder struct {
	OrderID        uint
	OrderNo        string
	Status         string
	Amount         string
	FailureReason  string
	AmountMinor    string
	RefundedAmount string
	Currency       string
	Fulfillment    *Fulfillment
	RefundRecords  []jsonmap.JSON
}

func (order *UpstreamOrder) CallbackFulfillment() *Fulfillment {
	var result Fulfillment
	if order.Fulfillment != nil {
		result = *order.Fulfillment
	} else if order.AmountMinor == "" && order.FailureReason == "" {
		return nil
	}
	result.Amount, result.AmountMinor, result.Currency, result.FailureReason = order.Amount, order.AmountMinor, order.Currency, order.FailureReason
	return &result
}

type UpstreamConnection interface {
	CallbackURL() string
	RetryMax() int
	RetryIntervals() string
	CreateOrder(ctx context.Context, request CreateOrderRequest) (*CreateOrderResult, error)
	GetOrder(ctx context.Context, orderID uint) (*UpstreamOrder, error)
	CancelOrder(ctx context.Context, orderID uint) error
}

// UpstreamOrderByNoConnection is implemented by upstream protocols whose task
// identifiers are strings instead of numeric order IDs. Keeping this optional
// preserves the existing numeric protocol contract.
type UpstreamOrderByNoConnection interface {
	GetOrderByNo(ctx context.Context, orderNo string) (*UpstreamOrder, error)
}

// UpstreamOrderCancelByNoConnection is optional for protocols with string task IDs.
type UpstreamOrderCancelByNoConnection interface {
	CancelOrderByNo(ctx context.Context, orderNo string) error
}

// UseCase 是支付、HTTP、上游回调与 Worker 共享的正式采购应用契约。
type UseCase interface {
	CreateForOrder(orderID uint) error
	SubmitToUpstream(procurementOrderID uint) error
	PollUpstreamStatus(procurementOrderID uint) error
	SyncAcceptedOrders()
	HandleUpstreamCallback(procurementOrderID uint, upstreamStatus string, fulfillment *Fulfillment) error
	GetByID(id uint) (*procurementdomain.Order, error)
	GetByLocalOrderNo(localOrderNo string) (*procurementdomain.Order, error)
	List(filter ListFilter) ([]procurementdomain.Order, int64, error)
	StatsByStatus(filter ListFilter) (map[string]int64, error)
	FillParentOrderNo(order *procurementdomain.Order)
	RetryManual(id uint) error
	CancelManual(id uint) error
}
