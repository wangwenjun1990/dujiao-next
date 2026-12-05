package container

import (
	"context"

	"github.com/dujiao-next/internal/constants"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	redemptionapp "github.com/dujiao-next/internal/modules/redemption/application"
	redemption "github.com/dujiao-next/internal/modules/redemption/contract"
	redemptionstore "github.com/dujiao-next/internal/modules/redemption/infrastructure/gormstore"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/platform/database/gormdb"
)

func (c *Container) initRedemptionService() {
	c.RedemptionService = redemptionapp.New(redemptionstore.New(gormdb.DB),
		func(ctx context.Context, access redemption.Access, orderNo string) (*redemption.Source, error) {
			var order *orderdomain.Order
			var err error
			tenant := reseller.TenantOrMain(ctx)
			if access.UserID != 0 {
				order, err = c.OrderService.GetAnyOrderByUserOrderNoForTenant(tenant, orderNo, access.UserID)
			} else {
				order, err = c.OrderService.GetAnyOrderByGuestOrderNoForTenant(tenant, orderNo, access.Email, access.Password)
			}
			if err != nil || order == nil {
				return nil, redemption.ErrNotFound
			}
			proc, err := c.ProcurementOrderRepo.GetByLocalOrderID(order.ID)
			if err != nil {
				return nil, redemption.ErrUnavailable
			}
			if proc == nil || proc.UpstreamPayload == "" {
				return nil, redemption.ErrUnsupported
			}
			conn, err := c.SiteConnectionService.GetByID(proc.ConnectionID)
			if err != nil || conn == nil {
				return nil, redemption.ErrUnavailable
			}
			allowed := (order.Status == constants.OrderStatusDelivered || order.Status == constants.OrderStatusCompleted) &&
				order.RefundedAmount.IsZero() && conn.Status == constants.ConnectionStatusActive &&
				(proc.Status == constants.ProcurementStatusFulfilled || proc.Status == constants.ProcurementStatusCompleted)
			return &redemption.Source{OrderID: order.ID, ConnectionID: proc.ConnectionID, Payload: proc.UpstreamPayload, CanSubmit: allowed}, nil
		},
		func(ctx context.Context, connectionID uint) (redemption.Provider, error) {
			conn, err := c.SiteConnectionService.GetByID(connectionID)
			if err != nil || conn == nil {
				return nil, redemption.ErrUnavailable
			}
			adapter, err := c.SiteConnectionService.GetAdapter(conn)
			if err != nil {
				return nil, redemption.ErrUnavailable
			}
			provider, ok := adapter.(redemption.Provider)
			if !ok {
				return nil, redemption.ErrUnsupported
			}
			return provider, nil
		}, c.Config.App.SecretKey)
}
