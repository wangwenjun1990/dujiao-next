package catalogproductbootstrap

import (
	"testing"

	"github.com/dujiao-next/internal/constants"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	productwrite "github.com/dujiao-next/internal/modules/catalog/product/application/write"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestCreateGPTMappingWithRegionalSKUs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&productdomain.Product{}, &productdomain.ProductSKU{}, &mappingdomain.Mapping{}, &siteconnectiondomain.Connection{}); err != nil {
		t.Fatal(err)
	}
	conn := siteconnectiondomain.Connection{Protocol: constants.ConnectionProtocolGPTAPI, Status: constants.ConnectionStatusActive}
	if err := db.Create(&conn).Error; err != nil {
		t.Fatal(err)
	}
	service := New(Dependencies{Products: productstore.NewProductStore(db), SKUs: productstore.NewSKUStore(db)}).Write
	stock := 3
	inactive := false
	input := productwrite.CreateProductInput{Slug: "regional", TitleJSON: map[string]any{"zh-CN": "地区商品"}, GPTConnectionID: conn.ID + 1, PurchaseType: constants.ProductPurchaseMember, StockDisplayMode: constants.ProductStockDisplayStatus,
		SKUs: []productwrite.ProductSKUInput{
			{SKUCode: "US", SortOrder: 10, ManualStockTotal: &stock, PriceAmount: decimal.NewFromInt(80), CostPriceAmount: decimal.NewFromInt(70), SpecValuesJSON: map[string]any{"plan_id": "plus", "region_code": "US", "currency": "USD"}},
			{SKUCode: "CL", SortOrder: 1, ManualStockTotal: &stock, PriceAmount: decimal.NewFromInt(50), CostPriceAmount: decimal.NewFromInt(40), SpecValuesJSON: map[string]any{"plan_id": "plus", "region_code": "CL", "currency": "CLP"}},
			{SKUCode: "EG", SortOrder: 20, IsActive: &inactive, ManualStockTotal: &stock, PriceAmount: decimal.NewFromInt(10), CostPriceAmount: decimal.NewFromInt(5), SpecValuesJSON: map[string]any{"plan_id": "plus", "region_code": "EG", "currency": "EGP"}},
		}}
	if _, err := service.Create(input); err == nil {
		t.Fatal("missing connection accepted")
	}
	input.GPTConnectionID = conn.ID
	product, err := service.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if !product.IsMapped || product.FulfillmentType != constants.FulfillmentTypeUpstream || product.MaxPurchaseQuantity != 1 || product.ManualStockTotal != 6 || len(product.SKUs) != 2 || product.SKUs[0].SKUCode != "US" || product.CostPriceAmount.StringFixed(2) != "70.00" || product.PriceAmount.StringFixed(2) != "50.00" {
		t.Fatalf("invalid regional product %+v", product)
	}
	var mapping mappingdomain.Mapping
	if err := db.Where("local_product_id = ?", product.ID).First(&mapping).Error; err != nil || mapping.ConnectionID != conn.ID {
		t.Fatalf("mapping: %v %v", mapping, err)
	}
}
