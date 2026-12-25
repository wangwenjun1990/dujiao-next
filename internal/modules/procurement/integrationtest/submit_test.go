package procurement_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dujiao-next/internal/crypto"
	gptapp "github.com/dujiao-next/internal/modules/gptcard/application"
	gptcontract "github.com/dujiao-next/internal/modules/gptcard/contract"
	gptdomain "github.com/dujiao-next/internal/modules/gptcard/domain"
	gptstore "github.com/dujiao-next/internal/modules/gptcard/infrastructure/gormstore"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"

	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"

	"github.com/dujiao-next/internal/constants"
	procurementcontract "github.com/dujiao-next/internal/modules/procurement/contract"
	procurementgormstore "github.com/dujiao-next/internal/modules/procurement/infrastructure/gormstore"
	siteconnectionapp "github.com/dujiao-next/internal/modules/siteconnection/application"
)

// ── SubmitToUpstream tests ──

func TestSubmitToUpstream_Success(t *testing.T) {
	db := setupProcurementTestDB(t)

	order := createProcTestOrder(t, db, "PROC-SUBMIT-001", constants.OrderStatusPaid, constants.FulfillmentTypeUpstream)
	parent := createProcTestOrder(t, db, "PROC-SUBMIT-PARENT", constants.OrderStatusPaid, constants.FulfillmentTypeUpstream)
	if err := db.Model(order).Update("parent_id", parent.ID).Error; err != nil {
		t.Fatal(err)
	}
	// 创建 product mapping 和 sku mapping
	pm := &mappingdomain.Mapping{
		ConnectionID:      1,
		LocalProductID:    1,
		UpstreamProductID: 101,
		IsActive:          true,
	}
	db.Create(pm)
	sm := &mappingdomain.SKUMapping{
		ProductMappingID: pm.ID,
		LocalSKUID:       1,
		UpstreamSKUID:    201,
		UpstreamIsActive: true,
	}
	db.Create(sm)

	// mock upstream server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"order_id": 999,
			"order_no": "UP-999",
			"status":   "accepted",
		})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, err := connSvc.Create(siteconnectionapp.CreateInput{
		Name:      "test-upstream",
		BaseURL:   server.URL,
		ApiKey:    "key",
		ApiSecret: "secret",
		Protocol:  constants.ConnectionProtocolDujiaoNext,
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "pending")

	svc := newTestProcurementService(db, connSvc)

	if err := svc.SubmitToUpstream(proc.ID); err != nil {
		t.Fatalf("SubmitToUpstream: %v", err)
	}

	// 验证采购单状态 = accepted
	var updatedProc ProcurementOrder
	db.First(&updatedProc, proc.ID)
	if updatedProc.Status != "accepted" {
		t.Errorf("expected procurement status 'accepted', got %q", updatedProc.Status)
	}
	if updatedProc.UpstreamOrderID != 999 {
		t.Errorf("expected upstream_order_id=999, got %d", updatedProc.UpstreamOrderID)
	}
	if updatedProc.UpstreamOrderNo != "UP-999" {
		t.Errorf("expected upstream_order_no=UP-999, got %q", updatedProc.UpstreamOrderNo)
	}

	// 验证本地订单状态 = fulfilling
	var updatedOrder orderdomain.Order
	db.First(&updatedOrder, order.ID)
	if updatedOrder.Status != constants.OrderStatusFulfilling {
		t.Errorf("expected order status %q, got %q", constants.OrderStatusFulfilling, updatedOrder.Status)
	}
	if err := db.First(parent, parent.ID).Error; err != nil {
		t.Fatal(err)
	}
	if parent.Status != constants.OrderStatusFulfilling {
		t.Errorf("expected parent status %q, got %q", constants.OrderStatusFulfilling, parent.Status)
	}
}

func TestSubmitToUpstream_NonRetryableError_Rejects(t *testing.T) {
	db := setupProcurementTestDB(t)

	order := createProcTestOrder(t, db, "PROC-NONRETRY-001", constants.OrderStatusFulfilling, constants.FulfillmentTypeUpstream)
	pm := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
	db.Create(pm)
	sm := &mappingdomain.SKUMapping{ProductMappingID: pm.ID, LocalSKUID: 1, UpstreamSKUID: 201, UpstreamIsActive: true}
	db.Create(sm)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"ok":            false,
			"error_code":    "product_out_of_stock",
			"error_message": "product out of stock",
		})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, _ := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL,
		ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
	})

	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "pending")
	svc := newTestProcurementService(db, connSvc)

	// 不可重试错误应返回 error
	_ = svc.SubmitToUpstream(proc.ID)

	// 验证采购单状态 = rejected
	var updatedProc ProcurementOrder
	db.First(&updatedProc, proc.ID)
	if updatedProc.Status != "rejected" {
		t.Errorf("expected procurement status 'rejected', got %q", updatedProc.Status)
	}

	// 验证本地订单状态回退到 paid
	var updatedOrder orderdomain.Order
	db.First(&updatedOrder, order.ID)
	if updatedOrder.Status != constants.OrderStatusPaid {
		t.Errorf("expected order status %q after rejection, got %q", constants.OrderStatusPaid, updatedOrder.Status)
	}
}

func TestSubmitToUpstream_RetryableError_Retries(t *testing.T) {
	db := setupProcurementTestDB(t)

	order := createProcTestOrder(t, db, "PROC-RETRY-001", constants.OrderStatusFulfilling, constants.FulfillmentTypeUpstream)
	pm := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
	db.Create(pm)
	sm := &mappingdomain.SKUMapping{ProductMappingID: pm.ID, LocalSKUID: 1, UpstreamSKUID: 201, UpstreamIsActive: true}
	db.Create(sm)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"ok":            false,
			"error_code":    "server_error",
			"error_message": "temporary failure",
		})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, _ := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL,
		ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
		RetryMax: 3,
	})

	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "pending")
	svc := newTestProcurementService(db, connSvc)

	// 可重试错误不应返回 error（已入队重试）
	if err := svc.SubmitToUpstream(proc.ID); err != nil {
		t.Fatalf("expected no error for retryable failure, got: %v", err)
	}

	// 验证采购单状态 = failed（而非 rejected）
	var updatedProc ProcurementOrder
	db.First(&updatedProc, proc.ID)
	if updatedProc.Status != "failed" {
		t.Errorf("expected procurement status 'failed', got %q", updatedProc.Status)
	}
	if updatedProc.RetryCount != 1 {
		t.Errorf("expected retry_count=1, got %d", updatedProc.RetryCount)
	}
}

func TestHandleSubmitFailure_MaxRetriesExhausted(t *testing.T) {
	db := setupProcurementTestDB(t)

	order := createProcTestOrder(t, db, "PROC-MAXRETRY-001", constants.OrderStatusFulfilling, constants.FulfillmentTypeUpstream)
	productMapping := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
	db.Create(productMapping)
	db.Create(&mappingdomain.SKUMapping{
		ProductMappingID: productMapping.ID,
		LocalSKUID:       1,
		UpstreamSKUID:    201,
		UpstreamIsActive: true,
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":            false,
			"error_code":    "server_error",
			"error_message": "timeout after retries",
		})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, err := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL,
		ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
		RetryMax: 2, RetryIntervals: "[30,60]",
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "failed")
	// 设置 retry_count 已达上限
	db.Model(proc).Update("retry_count", 2)

	svc := newTestProcurementService(db, connSvc)

	// 通过公开提交入口验证：可重试错误在次数耗尽后仍必须转为 rejected。
	_ = svc.SubmitToUpstream(proc.ID)

	// 验证采购单状态 = rejected
	var updatedProc ProcurementOrder
	db.First(&updatedProc, proc.ID)
	if updatedProc.Status != "rejected" {
		t.Errorf("expected procurement status 'rejected', got %q", updatedProc.Status)
	}

	// 验证本地订单回退到 paid
	var updatedOrder orderdomain.Order
	db.First(&updatedOrder, order.ID)
	if updatedOrder.Status != constants.OrderStatusPaid {
		t.Errorf("expected order status %q, got %q", constants.OrderStatusPaid, updatedOrder.Status)
	}
}

func TestCancelManual_AcceptedKeepsStatusWhenUpstreamRefuses(t *testing.T) {
	db := setupProcurementTestDB(t)
	order := createProcTestOrder(t, db, "PROC-CANCEL-001", constants.OrderStatusFulfilling, constants.FulfillmentTypeUpstream)

	// 上游已支付的订单不允许取消
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": "cancel_not_allowed"})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, err := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL, ApiKey: "key", ApiSecret: "secret",
		Protocol: constants.ConnectionProtocolDujiaoNext,
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}
	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, constants.ProcurementStatusAccepted)
	db.Model(proc).Update("upstream_order_id", 999)

	svc := newTestProcurementService(db, connSvc)
	if err := svc.CancelManual(proc.ID); !errors.Is(err, procurementcontract.ErrUpstreamCancelRefused) {
		t.Fatalf("expected ErrUpstreamCancelRefused, got %v", err)
	}
	var reloaded ProcurementOrder
	db.First(&reloaded, proc.ID)
	if reloaded.Status != constants.ProcurementStatusAccepted {
		t.Fatalf("expected procurement to stay accepted, got %q", reloaded.Status)
	}
}

// 上游以非 200 + 错误码拒单（如余额不足）时按错误码判断，不可重试的直接拒绝，不反复打上游。
func TestSubmitToUpstream_HTTPErrorWithNonRetryableCode_Rejects(t *testing.T) {
	db := setupProcurementTestDB(t)
	order := createProcTestOrder(t, db, "PROC-HTTP402-001", constants.OrderStatusFulfilling, constants.FulfillmentTypeUpstream)
	pm := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
	db.Create(pm)
	db.Create(&mappingdomain.SKUMapping{ProductMappingID: pm.ID, LocalSKUID: 1, UpstreamSKUID: 201, UpstreamIsActive: true})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": "insufficient_balance", "error_message": "balance not enough"})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, _ := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL,
		ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
	})
	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "pending")
	_ = newTestProcurementService(db, connSvc).SubmitToUpstream(proc.ID)

	var updated ProcurementOrder
	db.First(&updated, proc.ID)
	if updated.Status != constants.ProcurementStatusRejected || updated.RetryCount != 0 {
		t.Fatalf("expected rejected without retries, got status=%q retry_count=%d", updated.Status, updated.RetryCount)
	}
}

// 本地订单已退款时（如巡检补投历史积压单），不能再去上游下单扣款。
func TestSubmitToUpstream_LocalOrderRefunded_RejectsWithoutCallingUpstream(t *testing.T) {
	db := setupProcurementTestDB(t)
	order := createProcTestOrder(t, db, "PROC-REFUNDED-001", constants.OrderStatusRefunded, constants.FulfillmentTypeUpstream)
	pm := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
	db.Create(pm)
	db.Create(&mappingdomain.SKUMapping{ProductMappingID: pm.ID, LocalSKUID: 1, UpstreamSKUID: 201, UpstreamIsActive: true})

	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "order_id": 999, "order_no": "UP-999"})
	}))
	defer server.Close()

	connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
	conn, _ := connSvc.Create(siteconnectionapp.CreateInput{
		Name: "test-upstream", BaseURL: server.URL,
		ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
	})
	proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "failed")
	if err := newTestProcurementService(db, connSvc).SubmitToUpstream(proc.ID); err != nil {
		t.Fatalf("SubmitToUpstream: %v", err)
	}

	var updated ProcurementOrder
	db.First(&updated, proc.ID)
	if called || updated.Status != constants.ProcurementStatusRejected {
		t.Fatalf("expected rejected without upstream call, got called=%v status=%q", called, updated.Status)
	}
}

// 下单响应回来前采购单已被回调推进或被管理员取消：不回退状态，但必须补记上游订单号供对账与退款同步。
func TestSubmitToUpstream_StatusChangedDuringRequest_KeepsStatusAndRecordsUpstreamOrder(t *testing.T) {
	for _, concurrent := range []string{constants.ProcurementStatusFulfilled, constants.ProcurementStatusCanceled} {
		t.Run(concurrent, func(t *testing.T) {
			db := setupProcurementTestDB(t)
			order := createProcTestOrder(t, db, "PROC-RACE-"+concurrent, constants.OrderStatusPaid, constants.FulfillmentTypeUpstream)
			pm := &mappingdomain.Mapping{ConnectionID: 1, LocalProductID: 1, UpstreamProductID: 101, IsActive: true}
			db.Create(pm)
			db.Create(&mappingdomain.SKUMapping{ProductMappingID: pm.ID, LocalSKUID: 1, UpstreamSKUID: 201, UpstreamIsActive: true})

			var procID uint
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				db.Model(&ProcurementOrder{}).Where("id = ?", procID).Update("status", concurrent)
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"ok": true, "order_id": 999, "order_no": "UP-999", "amount": "50.00", "currency": "CNY"})
			}))
			defer server.Close()

			connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
			conn, _ := connSvc.Create(siteconnectionapp.CreateInput{
				Name: "test-upstream", BaseURL: server.URL,
				ApiKey: "key", ApiSecret: "secret", Protocol: constants.ConnectionProtocolDujiaoNext,
			})
			procID = createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, "pending").ID
			if err := newTestProcurementService(db, connSvc).SubmitToUpstream(procID); err != nil {
				t.Fatalf("SubmitToUpstream: %v", err)
			}

			var updated ProcurementOrder
			db.First(&updated, procID)
			if updated.Status != concurrent || updated.UpstreamOrderID != 999 || updated.UpstreamOrderNo != "UP-999" {
				t.Fatalf("expected status=%q with upstream order recorded, got status=%q upstream_order_id=%d no=%q",
					concurrent, updated.Status, updated.UpstreamOrderID, updated.UpstreamOrderNo)
			}
		})
	}
}

type retryRecordingQueue struct {
	submitted []uint
	delays    []time.Duration
}

func (q *retryRecordingQueue) EnqueueSubmit(id uint, delay time.Duration) error {
	q.submitted = append(q.submitted, id)
	q.delays = append(q.delays, delay)
	return nil
}

func (*retryRecordingQueue) EnqueuePoll(uint, time.Duration) error { return nil }

var _ procurementcontract.Enqueuer = (*retryRecordingQueue)(nil)

func TestRetryManualResetsRejectedProcurementAndQueuesSubmission(t *testing.T) {
	db := setupProcurementTestDB(t)
	localOrder := createProcTestOrder(t, db, "PROC-MANUAL-RETRY-001", constants.OrderStatusPaid, constants.FulfillmentTypeUpstream)
	proc := createTestProcurementOrder(t, db, 1, localOrder.ID, localOrder.OrderNo, constants.ProcurementStatusRejected)
	nextRetry := time.Now().Add(time.Minute)
	if err := db.Model(proc).Updates(map[string]any{
		"retry_count":   4,
		"next_retry_at": nextRetry,
		"error_message": "invalid session",
	}).Error; err != nil {
		t.Fatalf("set retry state: %v", err)
	}

	queue := &retryRecordingQueue{}
	service := newTestProcurementServiceWithQueue(db, nil, queue)
	if err := service.RetryManual(proc.ID); err != nil {
		t.Fatalf("RetryManual: %v", err)
	}

	var updated ProcurementOrder
	if err := db.First(&updated, proc.ID).Error; err != nil {
		t.Fatalf("reload procurement order: %v", err)
	}
	if updated.Status != constants.ProcurementStatusPending || updated.RetryCount != 0 || updated.NextRetryAt != nil || updated.ErrorMessage != "" {
		t.Fatalf("manual retry did not reset procurement state: %+v", updated)
	}
	if len(queue.submitted) != 1 || queue.submitted[0] != proc.ID || len(queue.delays) != 1 || queue.delays[0] != 0 {
		t.Fatalf("expected immediate submit job for procurement %d, got ids=%v delays=%v", proc.ID, queue.submitted, queue.delays)
	}
}

func TestRegionalProcurementFunds(t *testing.T) {
	for _, tc := range []struct{ result, region, currency, balance string }{
		{"succeeded", "US", "USD", "40.01"},
		{"succeeded", "CL", "CLP", "40.00"},
		{"failed", "EG", "EGP", "50.00"},
		{"timeout", "PH", "PHP", "50.00"},
		{"timeout", "EG", "EGP", "50.00"},
		{"declined", "PH", "PHP", "50.00"},
	} {
		t.Run(tc.region+tc.result, func(t *testing.T) {
			db := setupProcurementTestDB(t)
			if err := db.AutoMigrate(&gptdomain.Card{}, &gptdomain.Reservation{}, &gptdomain.ExchangeRate{}); err != nil {
				t.Fatal(err)
			}
			store := gptstore.New(db).WithUnconfirmedCharges(procurementgormstore.UnconfirmedGPTCharges)
			cards := gptapp.NewService(store, "test-key")
			if err := cards.SetExchangeRate(decimal.NewFromInt(7), nil); err != nil {
				t.Fatal(err)
			}
			if err := cards.Create(gptcontract.CardInput{Name: "mock", Number: "fake", ExpMonth: "01", ExpYear: "32", CVC: "mock", MaxUses: 2, Enabled: true, SupportedRegions: []string{tc.region}}); err != nil {
				t.Fatal(err)
			}
			if err := cards.SetBalance(1, money.FromDecimal(decimal.NewFromInt(50))); err != nil {
				t.Fatal(err)
			}
			order := createProcTestOrder(t, db, "GPT-REGION", constants.OrderStatusPaid, constants.FulfillmentTypeUpstream)
			cipher, err := crypto.Encrypt(crypto.DeriveKey("test-key"), `{"mock":true}`)
			if err != nil {
				t.Fatal(err)
			}
			item := order.Items[0]
			item.SKUSnapshotJSON = jsonmap.JSON{"plan_id": "manual-plan", "region_code": tc.region, "currency": tc.currency}
			item.ManualFormSubmissionJSON = jsonmap.JSON{"session_cipher": cipher, "regionCode": "bad", "currency": "bad"}
			item.CostPrice = money.FromDecimal(decimal.NewFromInt(70))
			if err := db.Save(&item).Error; err != nil {
				t.Fatal(err)
			}
			var posts, gets atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					posts.Add(1)
					if pending, err := cards.ListPendingReservations(); err != nil || len(pending) != 0 {
						t.Error("request in progress listed for manual reconciliation")
					}
					var req map[string]any
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req["planId"] != "manual-plan" || req["regionCode"] != tc.region || req["currency"] != tc.currency {
						t.Error("wrong order snapshot")
					}
					cardFields, _ := req["card"].(map[string]any)
					if cardFields["month"] != float64(1) || cardFields["year"] != float64(32) {
						t.Error("incorrect month/year fields")
					}
					switch tc.result {
					case "timeout":
						if posts.Load() == 1 {
							w.WriteHeader(http.StatusGatewayTimeout)
						} else {
							_, _ = w.Write([]byte(`{"ok":true,"task":{"id":"retry-task","status":"queued"}}`))
						}
					case "declined":
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(`{"ok":false,"message":"declined"}`))
					default:
						_, _ = w.Write([]byte(`{"ok":true,"task":{"id":"mock-task","status":"queued"}}`))
					}
					return
				}
				gets.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "task": map[string]any{"id": "mock-task", "status": tc.result, "amountMinor": 999, "currency": tc.currency, "diagnostic": map[string]any{"summary": "declined"}}})
			}))
			defer server.Close()
			connSvc := newTestSiteConnectionService(db, "test-key", t.TempDir())
			conn, err := connSvc.Create(siteconnectionapp.CreateInput{Name: "mock", BaseURL: server.URL, ApiKey: "test-api", Protocol: constants.ConnectionProtocolGPTAPI})
			if err != nil {
				t.Fatal(err)
			}
			svc := newTestProcurementService(db, connSvc)
			proc := createTestProcurementOrder(t, db, conn.ID, order.ID, order.OrderNo, constants.ProcurementStatusPending)
			err = svc.SubmitToUpstream(proc.ID)
			if tc.result == "timeout" || tc.result == "declined" {
				if err == nil {
					t.Fatal("expected failed request")
				}
				updated, loadErr := svc.GetByID(proc.ID)
				if loadErr != nil || updated.Status != constants.ProcurementStatusRejected || updated.TraceID != proc.TraceID {
					t.Fatalf("unexpected failure: %v %v", err, loadErr)
				}
				if tc.result == "timeout" && (svc.RetryManual(proc.ID) == nil || svc.CancelManual(proc.ID) == nil) {
					t.Fatal("unreconciled timeout retried or canceled")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				card, err := store.Get(1)
				if err != nil || card.ReservedBalance.StringFixed(2) != "15.00" || card.UsedCount != 0 {
					t.Fatal("queued request settled prematurely")
				}
				for range 2 {
					if err := svc.PollUpstreamStatus(proc.ID); err != nil {
						t.Fatal(err)
					}
				}
				updated, err := svc.GetByID(proc.ID)
				if err != nil || updated.UpstreamAmountMinor != "999" || updated.UpstreamCurrency != tc.currency || (tc.result == "succeeded" && (updated.GPTChargeEstimated != (tc.currency != "USD") || updated.GPTChargeUSDT.Add(decimal.RequireFromString(tc.balance)).StringFixed(2) != "50.00")) {
					t.Fatalf("missing amount: %+v, %v", updated, err)
				}
				if _, _, err := svc.List(procurementcontract.ListFilter{}); err != nil {
					t.Fatal(err)
				}
				if gets.Load() != 1 {
					t.Fatalf("expected only the status poll, got %d task queries", gets.Load())
				}
			}
			card, err := store.Get(1)
			if err != nil || posts.Load() != 1 || card.Balance.StringFixed(2) != tc.balance {
				t.Fatalf("incorrect balance or duplicate request: %v, %d", card.Balance, posts.Load())
			}
			switch tc.result {
			case "timeout":
				if !card.Enabled || card.ReservedCount != 1 {
					t.Fatal("unknown result did not retain hold")
				}
				if pending, err := cards.ListPendingReservations(); err != nil || len(pending) != 1 {
					t.Fatalf("timeout missing from reconciliation: %v", err)
				}
				if tc.region == "EG" {
					if err := cards.ReconcileOrderReservation(proc.ID, false, money.Amount{}); err != nil {
						t.Fatal(err)
					}
					if err := svc.RetryManual(proc.ID); err != nil {
						t.Fatal(err)
					}
					if err := svc.SubmitToUpstream(proc.ID); err != nil {
						t.Fatal(err)
					}
					retried, err := svc.GetByID(proc.ID)
					if err != nil || retried.TraceID != proc.TraceID || retried.UpstreamOrderNo != "retry-task" || posts.Load() != 2 {
						t.Fatal("manual retry failed to reuse the original order")
					}
					return
				}
				if err := cards.ReconcileOrderReservation(proc.ID, true, money.FromDecimal(decimal.NewFromInt(12))); err != nil {
					t.Fatal(err)
				}
				reconciled, err := svc.GetByID(proc.ID)
				if err != nil || reconciled.GPTChargeEstimated || reconciled.GPTChargeUSDT.String() != "12.00" || svc.RetryManual(proc.ID) == nil {
					t.Fatal("manual charge was not recorded or duplicate charge allowed")
				}
			case "failed", "declined":
				if card.Enabled || card.DisabledReason != "declined" || card.ReservedCount != 0 {
					t.Fatalf("failure not recorded: %q", card.DisabledReason)
				}
			default:
				if !card.Enabled || card.UsedCount != 1 || card.ReservedCount != 0 {
					t.Fatal("unexpected final state")
				}
			}
		})
	}
}
