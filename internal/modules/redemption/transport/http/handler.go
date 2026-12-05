package redemptionhttp

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/dujiao-next/internal/modules/redemption/application"
	"github.com/dujiao-next/internal/modules/redemption/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ service *application.Service }

func New(service *application.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(read, write gin.IRoutes, guest bool) {
	read.GET("/orders/:order_no/redemptions", h.handle(guest, "list"))
	read.GET("/orders/:order_no/redemptions/:index/status", h.handle(guest, "status"))
	for _, action := range []string{"start", "check", "submit"} {
		write.POST("/orders/:order_no/redemptions/:index/"+action, h.handle(guest, action))
	}
}

func (h *Handler) handle(guest bool, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var access contract.Access
		var ok bool
		if guest {
			access.Email, access.Password, ok = ginutil.GetGuestCredentials(c)
			if !ok {
				ginutil.RespondError(c, response.CodeBadRequest, "error.auth_header_invalid", nil)
				return
			}
		} else {
			access.UserID, ok = ginutil.GetUserID(c)
			if !ok {
				return
			}
		}
		if action == "list" {
			views, err := h.service.List(c.Request.Context(), access, c.Param("order_no"))
			if err != nil {
				respondError(c, err)
				return
			}
			response.Success(c, views)
			return
		}
		index, err := strconv.Atoi(c.Param("index"))
		if err != nil || index < 0 {
			respondError(c, contract.ErrNotFound)
			return
		}
		var body struct {
			Credential string `json:"session_payload"`
		}
		if action == "check" || action == "submit" {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
			if c.ShouldBindJSON(&body) != nil {
				respondError(c, contract.ErrCredential)
				return
			}
		}
		view, err := h.service.Execute(c.Request.Context(), access, c.Param("order_no"), index, action, body.Credential)
		if err != nil {
			respondError(c, err)
			return
		}
		response.Success(c, view)
	}
}

func respondError(c *gin.Context, err error) {
	key, code := "error.redemption_unavailable", response.CodeBadRequest
	switch {
	case errors.Is(err, contract.ErrNotFound):
		key, code = "error.order_not_found", response.CodeNotFound
	case errors.Is(err, contract.ErrBusy):
		key = "error.redemption_busy"
	case errors.Is(err, contract.ErrCredential):
		key = "error.redemption_credential"
	case errors.Is(err, contract.ErrCheckRequired):
		key = "error.redemption_check_required"
	case errors.Is(err, contract.ErrConflict):
		key = "error.redemption_conflict"
	case errors.Is(err, contract.ErrExpired):
		key = "error.redemption_expired"
	case errors.Is(err, contract.ErrIneligible):
		key = "error.redemption_ineligible"
	case errors.Is(err, contract.ErrUnsupported):
		key = "error.redemption_unsupported"
	}
	// Never pass credential-bearing provider errors to the shared error logger.
	ginutil.RespondError(c, code, key, nil)
}
