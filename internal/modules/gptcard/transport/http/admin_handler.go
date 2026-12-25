package http

import (
	"strconv"

	"github.com/dujiao-next/internal/modules/gptcard/application"
	"github.com/dujiao-next/internal/modules/gptcard/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type AdminHandler struct{ service *application.Service }

func NewAdminHandler(service *application.Service) *AdminHandler {
	return &AdminHandler{service: service}
}

func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	admin.GET("/gpt-cards", handler.List)
	admin.GET("/gpt-cards/:id", handler.Get)
	admin.POST("/gpt-cards", handler.Create)
	admin.PATCH("/gpt-cards/:id", handler.Update)
	admin.PUT("/gpt-cards/:id/balance", handler.UpdateBalance)
	admin.GET("/gpt-card-exchange-rate", handler.GetExchangeRate)
	admin.PUT("/gpt-card-exchange-rate", handler.UpdateExchangeRate)
	admin.GET("/gpt-card-reservations/pending", handler.ListPendingReservations)
	admin.POST("/gpt-card-reservations/:order_id/reconcile", handler.ReconcileReservation)
	admin.DELETE("/gpt-cards/:id", handler.Delete)
}

func (h *AdminHandler) GetExchangeRate(c *gin.Context) {
	rate, err := h.service.GetExchangeRate()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal", err)
		return
	}
	response.Success(c, gin.H{"cny_per_usdt": rate.CNYPerUSDT, "safety_reserve_usdt": rate.SafetyReserve})
}

func (h *AdminHandler) UpdateExchangeRate(c *gin.Context) {
	var req struct {
		SafetyReserve *decimal.Decimal `json:"safety_reserve_usdt"`
		CNYPerUSDT    decimal.Decimal  `json:"cny_per_usdt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.SetExchangeRate(req.CNYPerUSDT, req.SafetyReserve); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}

func (h *AdminHandler) Get(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	card, err := h.service.EditView(id)
	if err != nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.not_found", err)
		return
	}
	response.Success(c, card)
}

func (h *AdminHandler) List(c *gin.Context) {
	cards, err := h.service.List()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal", err)
		return
	}
	response.Success(c, cards)
}

type cardRequest struct {
	Name             string   `json:"name"`
	Number           string   `json:"number"`
	ExpMonth         string   `json:"exp_month"`
	ExpYear          string   `json:"exp_year"`
	CVC              string   `json:"cvc"`
	MaxUses          *int     `json:"max_uses"`
	Enabled          *bool    `json:"enabled"`
	SortOrder        int      `json:"sort_order"`
	SupportedRegions []string `json:"supported_regions"`
}

func (r cardRequest) input() contract.CardInput {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	maxUses := 0
	if r.MaxUses != nil {
		maxUses = *r.MaxUses
	}
	return contract.CardInput{Name: r.Name, Number: r.Number, ExpMonth: r.ExpMonth, ExpYear: r.ExpYear, CVC: r.CVC, MaxUses: maxUses, Enabled: enabled, SortOrder: r.SortOrder, MaxUsesSet: r.MaxUses != nil, EnabledSet: r.Enabled != nil, SupportedRegions: r.SupportedRegions}
}
func (h *AdminHandler) Create(c *gin.Context) {
	var req cardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.Create(req.input()); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}
func (h *AdminHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req cardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.Update(uint(id), req.input()); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}

func (h *AdminHandler) UpdateBalance(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req struct {
		Balance money.Amount `json:"balance_usdt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.SetBalance(id, req.Balance); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}

func (h *AdminHandler) ListPendingReservations(c *gin.Context) {
	reservations, err := h.service.ListPendingReservations()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal", err)
		return
	}
	response.Success(c, reservations)
}

func (h *AdminHandler) ReconcileReservation(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "order_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req struct {
		Charged      *bool        `json:"charged" binding:"required"`
		ActualAmount money.Amount `json:"actual_amount_usdt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.ReconcileOrderReservation(orderID, *req.Charged, req.ActualAmount); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}
func (h *AdminHandler) Delete(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.Delete(id); err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal", err)
		return
	}
	response.Success(c, gin.H{"success": true})
}
