package application

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	appcrypto "github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/logger"
	procurementcontract "github.com/dujiao-next/internal/modules/procurement/contract"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	"github.com/dujiao-next/internal/shared/gptregion"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// SubmitToUpstream Worker 调用：向上游站点提交采购单
func (s *Service) SubmitToUpstream(procurementOrderID uint) error {
	procOrder, err := s.procRepo.GetByID(procurementOrderID)
	if err != nil {
		return fmt.Errorf("load procurement order: %w", err)
	}
	if procOrder == nil {
		return procurementcontract.ErrNotFound
	}
	// 校验状态
	if procOrder.Status != "pending" && procOrder.Status != "failed" {
		return procurementcontract.ErrStatusInvalid
	}

	// 获取连接和适配器
	connection, err := s.connections.Open(procOrder.ConnectionID)
	if err != nil {
		s.markProcurementError(procOrder, fmt.Sprintf("load connection failed: %v", err))
		return fmt.Errorf("load connection: %w", err)
	}
	if connection == nil {
		s.rejectProcurement(procOrder, fmt.Sprintf("connection %d not found", procOrder.ConnectionID))
		return nil // 永久性错误，不重试
	}

	// 加载本地订单获取 SKU 信息
	localOrder, err := s.orderRepo.GetByID(procOrder.LocalOrderID)
	if err != nil {
		s.markProcurementError(procOrder, fmt.Sprintf("load local order failed: %v", err))
		return fmt.Errorf("load local order: %w", err)
	}
	if localOrder == nil {
		s.rejectProcurement(procOrder, fmt.Sprintf("local order %d not found", procOrder.LocalOrderID))
		return nil // 永久性错误，不重试
	}
	// 本地订单已退款/取消等不再需要采购（如巡检补投的历史积压单），不能再去上游扣款
	if localOrder.Status != constants.OrderStatusPaid && localOrder.Status != constants.OrderStatusFulfilling {
		s.rejectProcurement(procOrder, fmt.Sprintf("local order %d status %s no longer needs procurement", localOrder.ID, localOrder.Status))
		return nil // 永久性错误，不重试
	}
	if len(localOrder.Items) == 0 {
		s.rejectProcurement(procOrder, fmt.Sprintf("local order %d has no items", localOrder.ID))
		return nil // 永久性错误，不重试
	}
	item := localOrder.Items[0]
	isGPTAPI := procOrder.Connection != nil && strings.EqualFold(strings.TrimSpace(procOrder.Connection.Protocol), constants.ConnectionProtocolGPTAPI)
	upstreamSKUID := item.SKUID
	if !isGPTAPI {
		var found bool
		upstreamSKUID, found, err = s.skuMapRepo.FindUpstreamSKUID(item.SKUID)
		if err != nil {
			s.markProcurementError(procOrder, fmt.Sprintf("lookup sku mapping failed: %v", err))
			return fmt.Errorf("lookup sku mapping: %w", err)
		}
		if !found {
			s.rejectProcurement(procOrder, fmt.Sprintf("no sku mapping for local sku %d", item.SKUID))
			return nil
		}
	}
	var selectedGPTCardID uint
	var selectedGPTCardLast4 string
	var planID, region, currency string
	requestStarted := false
	defer func() {
		if selectedGPTCardID > 0 && s.gptCards != nil && !requestStarted {
			if releaseErr := s.gptCards.ReleaseOrderReservation(procOrder.ID); releaseErr != nil {
				logger.Warnw("gpt_card_reservation_cleanup_failed", "card_id", selectedGPTCardID, "error", releaseErr)
			}
		}
	}()

	// GPT API subscriptions are intentionally submitted only after the shopper
	// has paid and supplied their session. Merchant-owned card details are
	// selected here and never accepted from the storefront form.
	if isGPTAPI {
		if procOrder.Connection.Status == constants.ConnectionStatusDisabled {
			return s.handleSubmitFailure(procOrder, connection, "GPT connection disabled", false)
		}
		if s.gptCards == nil {
			return s.handleSubmitFailure(procOrder, connection, "GPT card pool is not configured", false)
		}
		sessionValue, ok := item.ManualFormSubmissionJSON["session_cipher"]
		if !ok || sessionValue == nil {
			s.markProcurementError(procOrder, "waiting for customer session")
			return nil
		}
		var valid bool
		planID, region, currency, valid = gptregion.Plan(item.SKUSnapshot)
		if !valid || !item.CostPrice.IsPositive() || item.Quantity != 1 || len(localOrder.Items) != 1 {
			return s.handleSubmitFailure(procOrder, connection, "invalid GPT SKU snapshot", false)
		}
		setting, rateErr := s.gptCards.GetExchangeRate()
		if rateErr != nil || !setting.CNYPerUSDT.IsPositive() {
			return s.handleSubmitFailure(procOrder, connection, "CNY/USDT exchange rate is not configured", false)
		}
		expectedCharge := money.FromDecimal(item.CostPrice.Div(setting.CNYPerUSDT).Round(2))
		if !expectedCharge.IsPositive() {
			return s.handleSubmitFailure(procOrder, connection, "invalid GPT SKU cost", false)
		}
		reservationAmount := money.FromDecimal(expectedCharge.Add(setting.SafetyReserve))
		card, reservationStatus, cardErr := s.gptCards.ReserveForOrder(procOrder.ID, reservationAmount, expectedCharge, region)
		if cardErr != nil {
			return fmt.Errorf("load GPT card: %w", cardErr)
		}
		if card == nil {
			return s.handleSubmitFailure(procOrder, connection, "no eligible GPT card for the selected region and required balance", false)
		}
		if reservationStatus != "reserved" {
			logger.Warnw("gpt_card_duplicate_submission_blocked", "procurement_order_id", procOrder.ID, "reservation_status", reservationStatus)
			return nil
		}
		selectedGPTCardID = card.ID
		number, month, year, cvc, cardErr := s.gptCards.Decrypt(card)
		if cardErr != nil {
			return s.handleSubmitFailure(procOrder, connection, "invalid GPT card credentials", false)
		}
		// 上游协议使用 month 和 year 字段。
		// 上游账户积分余额与这张支付卡的资料是两套独立数据。
		raw, ok := sessionValue.(string)
		if !ok || strings.TrimSpace(raw) == "" {
			return s.handleSubmitFailure(procOrder, connection, "invalid session", false)
		}
		plain, decryptErr := appcrypto.Decrypt(s.secretKey, raw)
		if decryptErr != nil {
			return s.handleSubmitFailure(procOrder, connection, "invalid session", false)
		}
		var session map[string]any
		if err := json.Unmarshal([]byte(plain), &session); err != nil || len(session) == 0 {
			return s.handleSubmitFailure(procOrder, connection, "invalid session JSON", false)
		}
		proxyValue, _ := item.ManualFormSubmissionJSON["proxy_cipher"].(string)
		item.ManualFormSubmissionJSON = map[string]any{"session_json": session}
		upstreamMonth, _ := strconv.Atoi(month)
		upstreamYear, _ := strconv.Atoi(year)
		upstreamYear %= 100
		item.ManualFormSubmissionJSON["card"] = map[string]any{"number": number, "month": upstreamMonth, "year": upstreamYear, "cvc": cvc}
		if len(number) >= 4 {
			selectedGPTCardLast4 = number[len(number)-4:]
		}
		saved, saveErr := s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, procOrder.Status, map[string]any{
			"gpt_card_id": card.ID, "gpt_exchange_rate": setting.CNYPerUSDT, "upstream_currency": currency,
			"gpt_charge_usdt": expectedCharge, "gpt_charge_estimated": true,
		})
		if saveErr != nil || !saved {
			return saveErr
		}
		if strings.TrimSpace(proxyValue) != "" {
			proxy, proxyErr := appcrypto.Decrypt(s.secretKey, proxyValue)
			if proxyErr != nil {
				return s.handleSubmitFailure(procOrder, connection, "invalid proxy", false)
			}
			item.ManualFormSubmissionJSON["proxy"] = proxy
		}
	}

	// 构建上游请求
	req := procurementcontract.CreateOrderRequest{
		SKUID:     upstreamSKUID,
		GPTPlanID: planID, GPTRegion: region, GPTCurrency: currency,
		Quantity:          item.Quantity,
		MerchantCardID:    selectedGPTCardID,
		MerchantCardLast4: selectedGPTCardLast4,
		DownstreamOrderNo: localOrder.OrderNo,
		TraceID:           procOrder.TraceID,
		CallbackURL:       connection.CallbackURL(),
	}

	// 传递人工表单数据（如有）
	if len(item.ManualFormSubmissionJSON) > 0 {
		req.ManualFormData = item.ManualFormSubmissionJSON
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if isGPTAPI {
		started, beginErr := s.gptCards.BeginReservation(procOrder.ID)
		if beginErr != nil {
			return fmt.Errorf("begin GPT card reservation: %w", beginErr)
		}
		// 只有成功取得预占的提交者可以处理后续资金状态。
		requestStarted = true
		if !started {
			return nil
		}
	}
	resp, err := connection.CreateOrder(ctx, req)
	if err != nil {
		if isGPTAPI {
			return s.handleSubmitFailure(procOrder, connection, fmt.Sprintf("upstream request result unknown; reservation retained: %v", err), false)
		}
		return s.handleSubmitFailure(procOrder, connection, fmt.Sprintf("upstream request error: %v", err), true)
	}
	if !resp.OK {
		errMsg := resp.ErrorMessage
		if errMsg == "" {
			errMsg = resp.ErrorCode
		}
		if isGPTAPI {
			if errMsg == "" {
				errMsg = "upstream rejected order"
			}
			// 先记录拒绝，再释放预占，避免补投任务重复下单。
			rejectErr := s.handleSubmitFailure(procOrder, connection, errMsg, false)
			if disableErr := s.gptCards.DisableAndReleaseOrderReservation(procOrder.ID, errMsg); disableErr != nil {
				return fmt.Errorf("disable GPT card and release: %w", disableErr)
			}
			return rejectErr
		}
		return s.handleSubmitFailure(procOrder, connection, errMsg, isRetryableErrorCode(resp.ErrorCode))
	}
	// 采购已经受理，本地状态同步失败不能触发重复下单。
	markLocalOrderAccepted := func(now time.Time) {
		if localOrder.Status != constants.OrderStatusPaid || s.orderLifecycle == nil {
			return
		}
		if err := s.orderLifecycle.MarkUpstreamAccepted(localOrder.ID, localOrder.ParentID, now); err != nil {
			logger.Errorw("procurement_sync_accepted_status_failed", "local_order_id", localOrder.ID, "error", err)
		}
	}
	buildUpstreamFields := func(now time.Time) map[string]interface{} {
		fields := map[string]interface{}{
			"upstream_order_id": resp.OrderID,
			"upstream_order_no": strings.TrimSpace(resp.OrderNo),
			"updated_at":        now,
		}
		if amount := strings.TrimSpace(resp.Amount); amount != "" {
			parsed, parseErr := decimal.NewFromString(amount)
			if parseErr != nil {
				logger.Warnw("procurement_upstream_amount_ignored", "upstream_order_no", strings.TrimSpace(resp.OrderNo))
			} else {
				fields["upstream_amount"] = parsed.Round(2).StringFixed(2)
			}
		}
		if currency := strings.TrimSpace(resp.Currency); currency != "" {
			fields["upstream_currency"] = currency
		}
		if amountMinor := strings.TrimSpace(resp.AmountMinor); amountMinor != "" {
			fields["upstream_amount_minor"] = amountMinor
		}
		return fields
	}

	// 成功：更新状态，重置 retry_count 用于轮询阶段
	now := time.Now()
	upstreamFields := buildUpstreamFields(now)
	updates := maps.Clone(upstreamFields)
	if selectedGPTCardID > 0 {
		updates["gpt_card_id"] = selectedGPTCardID
	}
	updates["error_message"] = ""
	updates["retry_count"] = 0
	accepted, err := s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, constants.ProcurementStatusAccepted, updates)
	if err != nil {
		return fmt.Errorf("update procurement status: %w", err)
	}
	if !accepted {
		return s.recordUpstreamOrderAfterStatusChanged(procOrder.ID, resp.OrderNo, upstreamFields)
	}

	logger.Infow("procurement_order_accepted",
		"procurement_order_id", procOrder.ID,
		"upstream_order_id", resp.OrderID,
		"upstream_order_no", resp.OrderNo,
	)

	markLocalOrderAccepted(now)
	if isGPTAPI {
		if holdErr := s.gptCards.AcceptReservation(procOrder.ID); holdErr != nil {
			logger.Errorw("gpt_card_accept_reservation_failed", "procurement_order_id", procOrder.ID, "error", holdErr)
		}
	}

	// 入队结果轮询任务，作为回调的 fallback。
	if s.queue != nil {
		pollDelay := 30 * time.Second
		if procOrder.Connection != nil && strings.EqualFold(strings.TrimSpace(procOrder.Connection.Protocol), constants.ConnectionProtocolGPTAPI) {
			pollDelay = 5 * time.Second
		}
		_ = s.queue.EnqueuePoll(procOrder.ID, pollDelay)
	}

	return nil
}

// markProcurementError 记录错误信息但不改变状态（用于瞬态错误，asynq 可重试）
func (s *Service) markProcurementError(procOrder *procurementdomain.Order, errMsg string) {
	now := time.Now()
	_, _ = s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, procOrder.Status, map[string]interface{}{
		"error_message": errMsg,
		"updated_at":    now,
	})
	logger.Warnw("procurement_prepare_error",
		"procurement_order_id", procOrder.ID,
		"error", errMsg,
	)
}

// rejectProcurement 将采购单标记为 rejected（用于永久性配置错误，不值得重试）
// 同时回退本地订单状态并通知管理员
func (s *Service) rejectProcurement(procOrder *procurementdomain.Order, errMsg string) {
	now := time.Now()
	rejected, _ := s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, constants.ProcurementStatusRejected, map[string]interface{}{
		"error_message": errMsg,
		"updated_at":    now,
	})
	if !rejected {
		return
	}
	logger.Warnw("procurement_rejected_config_error",
		"procurement_order_id", procOrder.ID,
		"error", errMsg,
	)
	s.rollbackLocalOrderOnProcurementFailure(procOrder, errMsg)
}

// recordUpstreamOrderAfterStatusChanged 上游已成单，但采购单在请求途中被回调推进（如秒发卡密）或被管理员取消：
// 不回退状态，只补记上游订单号，否则对账与上游退款同步会跳过这单；被取消的需告警人工处理。
func (s *Service) recordUpstreamOrderAfterStatusChanged(id uint, upstreamOrderNo string, fields map[string]interface{}) error {
	current, err := s.procRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("reload procurement order: %w", err)
	}
	if current == nil {
		return procurementcontract.ErrNotFound
	}
	if _, err := s.procRepo.UpdateStatus(id, current.Status, current.Status, fields); err != nil {
		return fmt.Errorf("record upstream order: %w", err)
	}
	if current.Status == constants.ProcurementStatusCanceled {
		logger.Errorw("procurement_canceled_but_upstream_created",
			"procurement_order_id", id,
			"upstream_order_no", upstreamOrderNo,
		)
		s.notifyProcurementFailure(current, fmt.Sprintf("procurement canceled locally but upstream order %s was created and paid", upstreamOrderNo))
		return nil
	}
	logger.Infow("procurement_accept_skipped_status_changed", "procurement_order_id", id, "status", current.Status)
	return nil
}

// rollbackLocalOrderOnProcurementFailure 采购单终态失败时回退本地订单状态并通知管理员
func (s *Service) rollbackLocalOrderOnProcurementFailure(procOrder *procurementdomain.Order, errMsg string) {
	localOrder, err := s.orderRepo.GetByID(procOrder.LocalOrderID)
	if err != nil || localOrder == nil {
		return
	}
	if localOrder.Status == constants.OrderStatusFulfilling {
		now := time.Now()
		_ = s.orderRepo.UpdateStatus(localOrder.ID, constants.OrderStatusPaid, map[string]interface{}{
			"updated_at": now,
		})
		// 如果是子订单，同步父订单状态
		if localOrder.ParentID != nil && s.orderLifecycle != nil {
			_, _ = s.orderLifecycle.SyncParentStatus(*localOrder.ParentID, now)
		}
		logger.Infow("procurement_failure_order_rolled_back",
			"procurement_order_id", procOrder.ID,
			"local_order_id", localOrder.ID,
			"from_status", constants.OrderStatusFulfilling,
			"to_status", constants.OrderStatusPaid,
		)
	}
	s.notifyProcurementFailure(procOrder, errMsg)
}

// notifyProcurementFailure 发送采购失败异常告警
func (s *Service) notifyProcurementFailure(procOrder *procurementdomain.Order, errMsg string) {
	if s.notifications == nil {
		return
	}
	_ = s.notifications.NotifyFailure(procOrder, errMsg)
}

// handleSubmitFailure 处理提交失败
func (s *Service) handleSubmitFailure(procOrder *procurementdomain.Order, connection procurementcontract.UpstreamConnection, errMsg string, retryable bool) error {
	now := time.Now()

	if retryable && procOrder.RetryCount < connection.RetryMax() {
		intervals := parseRetryIntervals(connection.RetryIntervals())
		idx := procOrder.RetryCount
		if idx >= len(intervals) {
			idx = len(intervals) - 1
		}
		delay := intervals[idx]
		nextRetry := now.Add(delay)

		updates := map[string]interface{}{
			"retry_count":   procOrder.RetryCount + 1,
			"next_retry_at": &nextRetry,
			"error_message": errMsg,
			"updated_at":    now,
		}
		failed, err := s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, constants.ProcurementStatusFailed, updates)
		if err != nil {
			return fmt.Errorf("update procurement status (failed): %w", err)
		}
		if !failed {
			return nil
		}

		logger.Warnw("procurement_submit_failed_retryable",
			"procurement_order_id", procOrder.ID,
			"retry_count", procOrder.RetryCount+1,
			"next_retry_at", nextRetry,
			"error", errMsg,
		)

		// 按配置间隔延迟重试：上游超时可能仍在处理首个请求，立即重试会与之并发
		if s.queue != nil {
			if err := s.queue.EnqueueSubmit(procOrder.ID, delay); err != nil {
				logger.Warnw("procurement_enqueue_retry_failed", "procurement_order_id", procOrder.ID, "error", err)
			}
		}

		return nil
	}

	// 不可重试或已达上限：拒绝
	updates := map[string]interface{}{
		"error_message": errMsg,
		"updated_at":    now,
	}
	rejected, err := s.procRepo.UpdateStatus(procOrder.ID, procOrder.Status, constants.ProcurementStatusRejected, updates)
	if err != nil {
		return fmt.Errorf("update procurement status (rejected): %w", err)
	}
	if !rejected {
		return nil
	}

	logger.Warnw("procurement_submit_rejected",
		"procurement_order_id", procOrder.ID,
		"error", errMsg,
	)

	// 回退本地订单状态并通知管理员
	s.rollbackLocalOrderOnProcurementFailure(procOrder, errMsg)

	return fmt.Errorf("procurement rejected: %s", errMsg)
}

// isRetryableErrorCode 判断上游错误码是否可重试
func isRetryableErrorCode(code string) bool {
	nonRetryable := map[string]bool{
		"insufficient_balance": true,
		"payment_failed":       true,
		"product_unavailable":  true,
		"sku_unavailable":      true,
		"invalid_request":      true,
		"unauthorized":         true,
		"forbidden":            true,
		"duplicate_order":      true,
		"product_out_of_stock": true,
	}
	return !nonRetryable[strings.ToLower(strings.TrimSpace(code))]
}

// parseRetryIntervals 解析重试间隔配置（JSON 数组格式如 "[30,60,300]"）
func parseRetryIntervals(raw string) []time.Duration {
	raw = strings.TrimSpace(raw)
	// 移除方括号
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")

	if raw == "" {
		return []time.Duration{30 * time.Second, 60 * time.Second, 300 * time.Second}
	}

	parts := strings.Split(raw, ",")
	intervals := make([]time.Duration, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		seconds, err := strconv.Atoi(part)
		if err != nil || seconds <= 0 {
			continue
		}
		intervals = append(intervals, time.Duration(seconds)*time.Second)
	}

	if len(intervals) == 0 {
		return []time.Duration{30 * time.Second, 60 * time.Second, 300 * time.Second}
	}
	return intervals
}
