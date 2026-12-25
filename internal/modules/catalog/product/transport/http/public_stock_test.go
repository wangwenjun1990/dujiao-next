package producthttp

import (
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"testing"

	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"github.com/dujiao-next/internal/constants"
)

func TestDecorateProductStock_AutoSkipsInactiveSKUs(t *testing.T) {
	h := &PublicHandler{}
	product := &productdomain.Product{
		ID:              1,
		FulfillmentType: constants.FulfillmentTypeAuto,
		SKUs: []productdomain.ProductSKU{
			{
				ID:                 11,
				SKUCode:            productdomain.DefaultSKUCode,
				IsActive:           true,
				AutoStockAvailable: 2,
				AutoStockTotal:     3,
				AutoStockLocked:    1,
				AutoStockSold:      4,
			},
			{
				ID:                 12,
				SKUCode:            "DISABLED",
				IsActive:           false,
				AutoStockAvailable: 100,
				AutoStockTotal:     120,
				AutoStockLocked:    20,
				AutoStockSold:      50,
			},
		},
	}

	item := publicProductView{Product: *product}
	h.decorateProductStock(product, &item)

	if item.AutoStockAvailable != 2 {
		t.Fatalf("expected auto_stock_available=2, got %d", item.AutoStockAvailable)
	}
	if item.AutoStockTotal != 3 {
		t.Fatalf("expected auto_stock_total=3, got %d", item.AutoStockTotal)
	}
	if item.AutoStockLocked != 1 {
		t.Fatalf("expected auto_stock_locked=1, got %d", item.AutoStockLocked)
	}
	if item.AutoStockSold != 4 {
		t.Fatalf("expected auto_stock_sold=4, got %d", item.AutoStockSold)
	}
	if item.IsSoldOut {
		t.Fatalf("expected product not sold out when active sku has stock")
	}
}

func TestPublicProductResponseStatusModeMasksExactStock(t *testing.T) {
	h := &PublicHandler{}
	product := &productdomain.Product{
		ID:               1,
		FulfillmentType:  constants.FulfillmentTypeManual,
		StockDisplayMode: constants.ProductStockDisplayStatus,
		SKUs: []productdomain.ProductSKU{
			{
				ID:               11,
				SKUCode:          productdomain.DefaultSKUCode,
				IsActive:         true,
				ManualStockTotal: 37,
			},
		},
	}

	resp, err := h.decoratePublicProduct(product, nil)
	if err != nil {
		t.Fatalf("decoratePublicProduct failed: %v", err)
	}

	if resp.StockDisplayMode != constants.ProductStockDisplayStatus {
		t.Fatalf("expected stock_display_mode=status, got %q", resp.StockDisplayMode)
	}
	if !resp.StockQuantityHidden {
		t.Fatalf("expected product stock quantity to be hidden")
	}
	if resp.ManualStockAvailable == 37 {
		t.Fatalf("expected product manual stock to be masked, got exact value %d", resp.ManualStockAvailable)
	}
	if resp.StockDisplay != constants.ProductStockStatusInStock {
		t.Fatalf("expected product stock display in_stock, got %q", resp.StockDisplay)
	}
	if len(resp.SKUs) != 1 {
		t.Fatalf("expected one sku, got %d", len(resp.SKUs))
	}
	sku := resp.SKUs[0]
	if !sku.StockQuantityHidden {
		t.Fatalf("expected sku stock quantity to be hidden")
	}
	if sku.ManualStockTotal == 37 {
		t.Fatalf("expected sku manual stock to be masked, got exact value %d", sku.ManualStockTotal)
	}
	if sku.StockStatus != constants.ProductStockStatusInStock {
		t.Fatalf("expected sku stock status in_stock, got %q", sku.StockStatus)
	}
	if sku.IsSoldOut {
		t.Fatalf("expected sku to remain purchasable")
	}
}

func TestPublicProductResponseRangeModeReturnsBucketOnly(t *testing.T) {
	h := &PublicHandler{}
	product := &productdomain.Product{
		ID:               1,
		FulfillmentType:  constants.FulfillmentTypeManual,
		StockDisplayMode: constants.ProductStockDisplayRange,
		SKUs: []productdomain.ProductSKU{
			{
				ID:               11,
				SKUCode:          productdomain.DefaultSKUCode,
				IsActive:         true,
				ManualStockTotal: 42,
			},
		},
	}

	resp, err := h.decoratePublicProduct(product, nil)
	if err != nil {
		t.Fatalf("decoratePublicProduct failed: %v", err)
	}

	if resp.StockDisplay != constants.ProductStockDisplayRange21To50 {
		t.Fatalf("expected product stock range 21-50, got %q", resp.StockDisplay)
	}
	if resp.StockRangeMin == nil || *resp.StockRangeMin != 21 {
		t.Fatalf("expected range min 21, got %+v", resp.StockRangeMin)
	}
	if resp.StockRangeMax == nil || *resp.StockRangeMax != 50 {
		t.Fatalf("expected range max 50, got %+v", resp.StockRangeMax)
	}
	if resp.ManualStockAvailable == 42 {
		t.Fatalf("expected product manual stock to be masked, got exact value %d", resp.ManualStockAvailable)
	}
	if len(resp.SKUs) != 1 {
		t.Fatalf("expected one sku, got %d", len(resp.SKUs))
	}
	sku := resp.SKUs[0]
	if sku.StockDisplay != constants.ProductStockDisplayRange21To50 {
		t.Fatalf("expected sku stock range 21-50, got %q", sku.StockDisplay)
	}
	if sku.StockRangeMin == nil || *sku.StockRangeMin != 21 {
		t.Fatalf("expected sku range min 21, got %+v", sku.StockRangeMin)
	}
	if sku.StockRangeMax == nil || *sku.StockRangeMax != 50 {
		t.Fatalf("expected sku range max 50, got %+v", sku.StockRangeMax)
	}
	if sku.ManualStockTotal == 42 {
		t.Fatalf("expected sku manual stock to be masked, got exact value %d", sku.ManualStockTotal)
	}
}

type gptProductMapping struct{}

func (gptProductMapping) GetByLocalProductID(uint) (*mappingdomain.Mapping, error) {
	return &mappingdomain.Mapping{Connection: &siteconnectiondomain.Connection{Protocol: constants.ConnectionProtocolGPTAPI}}, nil
}

func TestPublicGPTStockUsesOnlyEnabledSKUs(t *testing.T) {
	h := PublicHandler{mappings: gptProductMapping{}}
	for _, tc := range []struct {
		enabled     bool
		stock, want int
	}{
		{true, 4, 4}, {true, 0, 0}, {false, -1, 0}, {true, -1, -1},
	} {
		p := productdomain.Product{
			ID: 1, IsMapped: true, FulfillmentType: constants.FulfillmentTypeUpstream, ManualStockTotal: 99,
			SKUs: []productdomain.ProductSKU{{ID: 1, IsActive: tc.enabled, ManualStockTotal: tc.stock, ManualStockLocked: 2}},
		}
		got, err := h.decoratePublicProduct(&p, nil)
		if err != nil || !got.IsGPTAPI || got.MaxPurchaseQuantity != 1 || got.ManualStockAvailable != tc.want || got.IsSoldOut != (tc.want == 0) {
			t.Fatalf("case %+v: stock=%d soldOut=%t GPT=%t limit=%d err=%v", tc, got.ManualStockAvailable, got.IsSoldOut, got.IsGPTAPI, got.MaxPurchaseQuantity, err)
		}
	}
}

func (g gptProductMapping) ListByLocalProductIDs(ids []uint) ([]mappingdomain.Mapping, error) {
	mapping, err := g.GetByLocalProductID(ids[0])
	mapping.LocalProductID = ids[0]
	return []mappingdomain.Mapping{*mapping}, err
}

func (gptProductMapping) ListByProductMapping(uint) ([]mappingdomain.SKUMapping, error) {
	panic("GPT stock must not read upstream SKU mappings")
}

func TestAdminGPTStockShowsLocalStockAndPurchaseLimit(t *testing.T) {
	h := AdminProductHandler{mappings: gptProductMapping{}, skuMappings: gptProductMapping{}}
	products := []productdomain.Product{{
		ID: 1, IsMapped: true, FulfillmentType: constants.FulfillmentTypeUpstream, ManualStockTotal: 99,
		SKUs: []productdomain.ProductSKU{
			{IsActive: true, ManualStockTotal: 3, ManualStockLocked: 2},
			{IsActive: false, ManualStockTotal: -1},
		},
	}}
	h.applyUpstreamDisplayTypes(products)
	got := products[0]
	if !got.IsGPTAPI || !got.IsMapped || got.FulfillmentType != constants.FulfillmentTypeManual ||
		got.ManualStockTotal != 3 || got.MaxPurchaseQuantity != 1 {
		t.Fatalf("unexpected GPT display: %+v", got)
	}
}

func TestGPTListPriceUsesLowestActiveSaleWithoutChangingDefault(t *testing.T) {
	p := &productdomain.Product{IsGPTAPI: true, SKUs: []productdomain.ProductSKU{
		{ID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(20))},
		{ID: 2, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(12))},
		{ID: 3, IsActive: false, PriceAmount: money.FromDecimal(decimal.NewFromInt(1))},
	}}
	if resolvePublicDisplaySKUID(p) != 2 || resolvePublicDisplayPrice(p).StringFixed(2) != "12.00" || p.SKUs[0].ID != 1 {
		t.Fatal("incorrect GPT price or default")
	}
	p.IsGPTAPI = false
	if resolvePublicDisplaySKUID(p) != 1 {
		t.Fatal("ordinary display SKU changed")
	}
}
