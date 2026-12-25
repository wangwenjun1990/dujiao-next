package contract

import (
	"slices"
	"strings"

	"github.com/dujiao-next/internal/constants"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
)

// LocalCatalogProtocols 返回由本地维护商品与库存的交付协议。
func LocalCatalogProtocols() []string {
	return []string{constants.ConnectionProtocolGPTAPI}
}

func UsesLocalCatalog(conn *siteconnectiondomain.Connection) bool {
	return conn != nil && slices.Contains(LocalCatalogProtocols(), strings.ToLower(strings.TrimSpace(conn.Protocol)))
}

// ListFilter 是连接列表查询条件。
type ListFilter struct {
	Status   string
	Page     int
	PageSize int
}

// Repository 是连接持久化端口。
type Repository interface {
	GetByID(id uint) (*siteconnectiondomain.Connection, error)
	GetByApiKey(apiKey string) (*siteconnectiondomain.Connection, error)
	Create(conn *siteconnectiondomain.Connection) error
	Update(conn *siteconnectiondomain.Connection) error
	Delete(id uint) error
	List(filter ListFilter) ([]siteconnectiondomain.Connection, int64, error)
	ListActive() ([]siteconnectiondomain.Connection, error)
}
