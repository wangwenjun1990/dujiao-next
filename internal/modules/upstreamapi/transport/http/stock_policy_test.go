package upstreamhttp

import (
	"testing"

	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	memberlevelapp "github.com/dujiao-next/internal/modules/memberlevel/application"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"github.com/dujiao-next/internal/constants"
)

func TestComputeSKUStockUsesRemainingManualStockWithoutSubtractingLockedAgain(t *testing.T) {
	product := productdomain.Product{FulfillmentType: constants.FulfillmentTypeManual}
	sku := productdomain.ProductSKU{
		ManualStockTotal:  5,
		ManualStockLocked: 4,
	}

	status, quantity := computeSKUStock(product, sku)
	if quantity != 5 {
		t.Fatalf("manual_stock_total already represents remaining stock; quantity want 5 got %d", quantity)
	}
	if status != constants.ProductStockStatusLowStock {
		t.Fatalf("upstream API threshold should classify quantity 5 as low_stock, got %q", status)
	}
}

type catalogStockMappings struct{}

func (catalogStockMappings) ListByLocalProductIDs([]uint) ([]mappingdomain.Mapping, error) {
	return []mappingdomain.Mapping{
		{LocalProductID: 1, Connection: &siteconnectiondomain.Connection{Protocol: " GPT-API "}},
		{LocalProductID: 2, UpstreamFulfillmentType: constants.FulfillmentTypeManual},
		{LocalProductID: 3, UpstreamFulfillmentType: constants.FulfillmentTypeAuto},
	}, nil
}

func (catalogStockMappings) GetByLocalSKUID(id uint) (*mappingdomain.SKUMapping, error) {
	return &mappingdomain.SKUMapping{UpstreamStock: int(id) + 10}, nil
}

func TestCatalogStockSourceIndependentOfDisplayType(t *testing.T) {
	h := Handler{Dependencies: Dependencies{ProductMappings: catalogStockMappings{}, SKUMappings: catalogStockMappings{}}}
	var products []productdomain.Product
	for id := uint(1); id <= 3; id++ {
		products = append(products, productdomain.Product{
			ID: id, FulfillmentType: constants.FulfillmentTypeUpstream, IsMapped: true,
			SKUs: []productdomain.ProductSKU{{ID: id, IsActive: true, ManualStockTotal: 4, ManualStockLocked: 1}},
		})
	}
	types := h.resolveEffectiveFulfillmentTypes(products)
	h.applyUpstreamStockToProducts(products)
	for i, want := range []int{4, 12, 13} {
		got := h.toUpstreamProductWithMemberPrice(products[i], memberlevelapp.UserPriceBook{}, 0, types)
		if len(got.SKUs) != 1 || got.SKUs[0].StockQuantity != want {
			t.Errorf("product %d: expected %d, got %+v", got.ID, want, got.SKUs)
		}
	}
}
