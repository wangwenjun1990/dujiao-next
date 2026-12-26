package productwrite

import (
	"fmt"
	"strings"
	"time"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/shared/gptregion"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// syncSingleProductSKU 把商品收敛为单规格模式：恰好保留一行 DEFAULT SKU，删除其余规格行。
//
// DEFAULT 行是单规格约定的内部表示（见 productdomain.DefaultSKUCode），后台不把它当作
// 一条"规格"展示，因此用户在界面上删除全部规格后保存，得到的就是这个状态。
//
// 删除会连带让被删 SKU 的卡密库存失去归属，因此复用多规格路径的库存守卫：
// 待删 SKU 只要还有可用或未核销的卡密库存，就拒绝而不是静默删除。
func (s *WriteService) syncSingleProductSKU(
	skuRepo SKURepository,
	cardSecretRepo CardSecretStockRepository,
	productID uint,
	fulfillmentType string,
	priceAmount decimal.Decimal,
	costPriceAmount decimal.Decimal,
	manualStockTotal *int,
) error {
	if skuRepo == nil || productID == 0 {
		return nil
	}
	skus, err := skuRepo.ListByProduct(productID, false)
	if err != nil {
		return err
	}
	// 事务内校验完整规格集，商品详情只预加载启用项，不能据此删除停用的上游规格。
	if fulfillmentType == constants.FulfillmentTypeUpstream && len(skus) > 1 {
		return productcontract.ErrProductSKUInvalid
	}
	if len(skus) == 0 {
		return skuRepo.Create(&productdomain.ProductSKU{
			ProductID:         productID,
			SKUCode:           productdomain.DefaultSKUCode,
			SpecValuesJSON:    jsonmap.JSON{},
			PriceAmount:       money.FromDecimal(priceAmount),
			CostPriceAmount:   money.FromDecimal(costPriceAmount),
			ManualStockTotal:  derefStock(manualStockTotal),
			ManualStockLocked: 0,
			ManualStockSold:   0,
			IsActive:          true,
			SortOrder:         0,
		})
	}
	targetIndex := pickSingleModeTargetSKUIndex(skus)
	if targetIndex < 0 || targetIndex >= len(skus) {
		return productcontract.ErrProductSKUInvalid
	}

	// 先确认待删除的行可以安全删除，避免删到一半才发现有卡密库存。
	for i := range skus {
		if i == targetIndex {
			continue
		}
		if err := ensureSKURemovable(cardSecretRepo, productID, fulfillmentType, skus[i]); err != nil {
			return err
		}
	}

	target := skus[targetIndex]
	target.PriceAmount = money.FromDecimal(priceAmount)
	if fulfillmentType != constants.FulfillmentTypeUpstream {
		target.CostPriceAmount = money.FromDecimal(costPriceAmount)
	}
	// nil 表示本次未修改库存：保留 SKU 上被下单预占后的实时值
	if manualStockTotal != nil {
		target.ManualStockTotal = *manualStockTotal
	}
	target.IsActive = true
	target.SpecValuesJSON = jsonmap.JSON{}
	// 切回单规格后这行 SKU 在后台编辑框里是隐藏的（只有一行且编码为 DEFAULT），
	// 残留的返利比例既看不到也清不掉，却仍会被 ResolveAffiliateRate 优先采用。
	// 因此合并时清空，回到「跟随商品 / 全站」语义。
	target.AffiliateRatePercent = nil
	if strings.ToUpper(strings.TrimSpace(target.SKUCode)) != strings.ToUpper(productdomain.DefaultSKUCode) {
		// 改名为 DEFAULT 前先清理同编码的软删除残留，否则会撞唯一索引。
		if err := skuRepo.PurgeSoftDeletedByProductAndCode(productID, productdomain.DefaultSKUCode); err != nil {
			return err
		}
		target.SKUCode = productdomain.DefaultSKUCode
	}
	if err := skuRepo.Update(&target); err != nil {
		return err
	}

	for i := range skus {
		if i == targetIndex {
			continue
		}
		if err := skuRepo.Delete(skus[i].ID); err != nil {
			return err
		}
	}
	return nil
}

// ensureSKURemovable 在自动发货场景下校验该 SKU 是否可以安全删除（无卡密库存占用）。
// 非自动发货或未注入卡密仓储时直接放行。
func ensureSKURemovable(cardSecretRepo CardSecretStockRepository, productID uint, fulfillmentType string, sku productdomain.ProductSKU) error {
	if cardSecretRepo == nil || productID == 0 || strings.TrimSpace(fulfillmentType) != constants.FulfillmentTypeAuto {
		return nil
	}
	total, available, used, err := cardSecretRepo.CountByProduct(productID, sku.ID)
	if err != nil {
		return err
	}
	if available > 0 || total-used > 0 {
		return productcontract.ErrProductSKUHasCardSecretStock
	}
	return nil
}

// pickSingleModeTargetSKUIndex 选择单规格模式下存续的那一行。
// 单规格模式的唯一存续行必须是 DEFAULT，因此优先复用已存在的 DEFAULT 行（无论当前是否启用），
// 避免每次保存都新建一行；只有确实没有 DEFAULT 行时才退化为挑一个现有行改名。
func pickSingleModeTargetSKUIndex(skus []productdomain.ProductSKU) int {
	if len(skus) == 0 {
		return -1
	}
	defaultCode := strings.ToUpper(strings.TrimSpace(productdomain.DefaultSKUCode))

	for i := range skus {
		if strings.ToUpper(strings.TrimSpace(skus[i].SKUCode)) == defaultCode {
			return i
		}
	}
	for i := range skus {
		if skus[i].IsActive {
			return i
		}
	}
	return 0
}

type normalizedProductSKU struct {
	ID               uint
	SKUCode          string
	SpecValuesJSON   jsonmap.JSON
	PriceAmount      money.Amount
	CostUSDT         *money.Amount
	CostPriceAmount  money.Amount
	ManualStockTotal int
	KeepManualStock  bool // 未提交库存：落库时保留现有实时值
	// AffiliateRatePercent 为 SKU 级返利比例；nil 表示继承商品/全站比例。
	AffiliateRatePercent    *money.Amount
	AffiliateRatePercentSet bool // 请求是否携带该字段：未携带时保留 SKU 现有比例
	IsActive                bool
	SortOrder               int
}

// validateProductAffiliateRate 校验返利比例是否落在 0-100。
func validateProductAffiliateRate(rate *money.Amount) error {
	if rate == nil {
		return nil
	}
	if rate.LessThan(decimal.Zero) || rate.GreaterThan(decimal.NewFromInt(100)) {
		return productcontract.ErrProductAffiliateRateInvalid
	}
	return nil
}

func (s *WriteService) normalizeProductSKUInputs(inputs []ProductSKUInput, fulfillmentType string, localStockManaged bool, existingSKUMap map[uint]productdomain.ProductSKU) ([]normalizedProductSKU, decimal.Decimal, int, error) {
	if len(inputs) == 0 {
		return nil, decimal.Zero, 0, productcontract.ErrProductSKUInvalid
	}
	useLocalStock := productdomain.UsesLocalSKUStock(fulfillmentType, localStockManaged)
	seenCode := make(map[string]struct{}, len(inputs))
	normalized := make([]normalizedProductSKU, 0, len(inputs))
	hasActive := false
	minActivePrice := decimal.Zero
	manualStockTotal := 0
	hasUnlimitedStock := false

	for _, input := range inputs {
		skuCode := strings.TrimSpace(input.SKUCode)
		if skuCode == "" {
			return nil, decimal.Zero, 0, productcontract.ErrProductSKUInvalid
		}
		codeKey := strings.ToLower(skuCode)
		if _, exists := seenCode[codeKey]; exists {
			return nil, decimal.Zero, 0, productcontract.ErrProductSKUCodeExists
		}
		seenCode[codeKey] = struct{}{}

		priceAmount := input.PriceAmount.Round(2)
		if priceAmount.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, 0, productcontract.ErrProductPriceInvalid
		}
		costPriceAmount := input.CostPriceAmount.Round(2)
		if costPriceAmount.LessThan(decimal.Zero) {
			return nil, decimal.Zero, 0, productcontract.ErrProductPriceInvalid
		}

		var existing productdomain.ProductSKU
		hasExisting := false
		if existingSKUMap != nil && input.ID > 0 {
			existing, hasExisting = existingSKUMap[input.ID]
			if !hasExisting {
				return nil, decimal.Zero, 0, productcontract.ErrProductSKUInvalid
			}
		}
		var costUSDT *money.Amount
		if input.CostUSDT != nil {
			amount := money.FromDecimal(*input.CostUSDT)
			costUSDT = &amount
		}
		keepManualStock := input.ManualStockTotal == nil && useLocalStock
		manualTotal := 0
		if input.ManualStockTotal != nil {
			manualTotal = *input.ManualStockTotal
		} else if hasExisting {
			manualTotal = existing.ManualStockTotal
		}
		if manualTotal < constants.ManualStockUnlimited {
			return nil, decimal.Zero, 0, productcontract.ErrManualStockInvalid
		}
		if !useLocalStock {
			manualTotal = 0
		}

		isActive := true
		if input.IsActive != nil {
			isActive = *input.IsActive
		}
		specValues := jsonmap.JSON{}
		if input.SpecValuesJSON != nil {
			specValues = jsonmap.JSON(input.SpecValuesJSON)
		}
		if err := validateProductAffiliateRate(input.AffiliateRatePercent); err != nil {
			return nil, decimal.Zero, 0, err
		}

		normalized = append(normalized, normalizedProductSKU{
			ID:                      input.ID,
			SKUCode:                 skuCode,
			SpecValuesJSON:          specValues,
			PriceAmount:             money.FromDecimal(priceAmount),
			CostPriceAmount:         money.FromDecimal(costPriceAmount),
			CostUSDT:                costUSDT,
			ManualStockTotal:        manualTotal,
			KeepManualStock:         keepManualStock,
			AffiliateRatePercent:    input.AffiliateRatePercent,
			AffiliateRatePercentSet: input.AffiliateRatePercentSet,
			IsActive:                isActive,
			SortOrder:               input.SortOrder,
		})

		if isActive {
			if !hasActive || priceAmount.LessThan(minActivePrice) {
				minActivePrice = priceAmount
			}
			hasActive = true
			if useLocalStock {
				if manualTotal == constants.ManualStockUnlimited {
					hasUnlimitedStock = true
				} else {
					manualStockTotal += manualTotal
				}
			}
		}
	}

	if !hasActive {
		return nil, decimal.Zero, 0, productcontract.ErrProductSKUInvalid
	}
	if !useLocalStock {
		manualStockTotal = 0
	} else if hasUnlimitedStock {
		manualStockTotal = constants.ManualStockUnlimited
	}
	return normalized, minActivePrice, manualStockTotal, nil
}

// 默认规格与前台首项一致，按排序值降序、ID 升序选取。
func normalizeGPTSKUs(rows []normalizedProductSKU) (decimal.Decimal, error) {
	var first *normalizedProductSKU
	seen := make(map[[2]string]bool)
	for i := range rows {
		row := &rows[i]
		plan, region, currency, ok := gptregion.Plan(row.SpecValuesJSON)
		key := [2]string{plan, region}
		if !ok || seen[key] || row.CostUSDT == nil || !row.CostUSDT.IsPositive() {
			return decimal.Zero, productcontract.ErrProductSKUInvalid
		}
		seen[key] = true
		row.SpecValuesJSON["plan_id"], row.SpecValuesJSON["region_code"], row.SpecValuesJSON["currency"] = plan, region, currency
		if row.IsActive && (first == nil || row.SortOrder > first.SortOrder ||
			(row.SortOrder == first.SortOrder && row.ID != 0 && (first.ID == 0 || row.ID < first.ID))) {
			first = row
		}
	}
	if first == nil {
		return decimal.Zero, productcontract.ErrProductSKUInvalid
	}
	// GPT 商品的官方成本以 USDT 为准。商品级人民币成本字段不参与
	// GPT 下单和信用卡预占，因此不再要求通过人民币汇率回填它。
	return decimal.Zero, nil
}

// minActiveCostPrice 从已标准化的 SKU 列表中取最低活跃 SKU 的成本价
func minActiveCostPrice(skus []normalizedProductSKU) decimal.Decimal {
	first := true
	min := decimal.Zero
	for _, s := range skus {
		if !s.IsActive {
			continue
		}
		d := s.CostPriceAmount.Decimal
		if first || d.LessThan(min) {
			min = d
			first = false
		}
	}
	return min
}

func (s *WriteService) applyProductSKUsWithStockGuard(
	skuRepo SKURepository,
	cardSecretRepo CardSecretStockRepository,
	productID uint,
	fulfillmentType string,
	rows []normalizedProductSKU,
	allowCodeSwap bool,
) error {
	if skuRepo == nil || productID == 0 || len(rows) == 0 {
		return productcontract.ErrProductSKUInvalid
	}
	existingRows, err := skuRepo.ListByProduct(productID, false)
	if err != nil {
		return err
	}
	existingByID := make(map[uint]productdomain.ProductSKU, len(existingRows))
	existingByCode := make(map[string]productdomain.ProductSKU, len(existingRows))
	for _, row := range existingRows {
		existingByID[row.ID] = row
		existingByCode[strings.ToLower(strings.TrimSpace(row.SKUCode))] = row
	}
	if err := s.ensureAutoSKUCardSecretStockSafe(cardSecretRepo, productID, fulfillmentType, existingRows, rows, existingByID, existingByCode); err != nil {
		return err
	}

	// PostgreSQL checks the unique (product_id, sku_code) index on every UPDATE.
	// Move all existing rows to temporary unique codes first so two SKU codes can
	// be swapped in one request without an intermediate unique-index conflict.
	if allowCodeSwap {
		temporarySuffix := time.Now().UnixNano()
		for index := range existingRows {
			existing := existingRows[index]
			existing.SKUCode = fmt.Sprintf("__dujiao_tmp_%d_%d_%d", productID, existing.ID, temporarySuffix+int64(index))
			if err := skuRepo.Update(&existing); err != nil {
				return err
			}
		}
	}

	kept := make(map[uint]struct{}, len(rows))
	for _, row := range rows {
		if row.ID > 0 {
			existing, ok := existingByID[row.ID]
			if !ok {
				return productcontract.ErrProductSKUInvalid
			}
			existing.SKUCode = row.SKUCode
			existing.SpecValuesJSON = row.SpecValuesJSON
			existing.PriceAmount = row.PriceAmount
			existing.CostPriceAmount = row.CostPriceAmount
			existing.CostUSDT = row.CostUSDT
			// 未携带返利比例时保留 SKU 现有值，避免旧页面提交时清空配置。
			if row.AffiliateRatePercentSet {
				existing.AffiliateRatePercent = row.AffiliateRatePercent
			}
			if !row.KeepManualStock {
				existing.ManualStockTotal = row.ManualStockTotal
			}
			existing.IsActive = row.IsActive
			existing.SortOrder = row.SortOrder
			if err := skuRepo.Update(&existing); err != nil {
				return err
			}
			kept[existing.ID] = struct{}{}
			existingByCode[strings.ToLower(strings.TrimSpace(existing.SKUCode))] = existing
			continue
		}

		codeKey := strings.ToLower(strings.TrimSpace(row.SKUCode))
		if existing, ok := existingByCode[codeKey]; ok {
			existing.SpecValuesJSON = row.SpecValuesJSON
			existing.PriceAmount = row.PriceAmount
			existing.CostPriceAmount = row.CostPriceAmount
			existing.CostUSDT = row.CostUSDT
			if row.AffiliateRatePercentSet {
				existing.AffiliateRatePercent = row.AffiliateRatePercent
			}
			if !row.KeepManualStock {
				existing.ManualStockTotal = row.ManualStockTotal
			}
			existing.IsActive = row.IsActive
			existing.SortOrder = row.SortOrder
			if err := skuRepo.Update(&existing); err != nil {
				return err
			}
			kept[existing.ID] = struct{}{}
			continue
		}

		// 清理同 sku_code 的软删除残留，避免唯一索引冲突
		if err := skuRepo.PurgeSoftDeletedByProductAndCode(productID, row.SKUCode); err != nil {
			return err
		}
		item := productdomain.ProductSKU{
			ProductID:            productID,
			SKUCode:              row.SKUCode,
			SpecValuesJSON:       row.SpecValuesJSON,
			PriceAmount:          row.PriceAmount,
			CostPriceAmount:      row.CostPriceAmount,
			CostUSDT:             row.CostUSDT,
			ManualStockTotal:     row.ManualStockTotal,
			ManualStockLocked:    0,
			ManualStockSold:      0,
			AffiliateRatePercent: row.AffiliateRatePercent,
			IsActive:             row.IsActive,
			SortOrder:            row.SortOrder,
		}
		if err := skuRepo.Create(&item); err != nil {
			return err
		}
		// GORM 的 default:true 会在创建时覆盖显式关闭的规格。
		if !row.IsActive && item.IsActive {
			item.IsActive = false
			if err := skuRepo.Update(&item); err != nil {
				return err
			}
		}
		kept[item.ID] = struct{}{}
	}

	for _, existing := range existingRows {
		if _, ok := kept[existing.ID]; ok {
			continue
		}
		if fulfillmentType == constants.FulfillmentTypeUpstream && existing.ManualStockLocked > 0 {
			return productcontract.ErrManualStockInvalid
		}
		if err := skuRepo.Delete(existing.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *WriteService) ensureAutoSKUCardSecretStockSafe(
	cardSecretRepo CardSecretStockRepository,
	productID uint,
	fulfillmentType string,
	existingRows []productdomain.ProductSKU,
	rows []normalizedProductSKU,
	existingByID map[uint]productdomain.ProductSKU,
	existingByCode map[string]productdomain.ProductSKU,
) error {
	if cardSecretRepo == nil || productID == 0 || strings.TrimSpace(fulfillmentType) != constants.FulfillmentTypeAuto {
		return nil
	}

	// nextActive 只收录本次保留的行；不在其中的行将被删除。
	nextActive := make(map[uint]bool, len(existingRows))
	for _, row := range rows {
		if row.ID > 0 {
			existing, ok := existingByID[row.ID]
			if !ok {
				return productcontract.ErrProductSKUInvalid
			}
			nextActive[existing.ID] = row.IsActive
			continue
		}

		codeKey := strings.ToLower(strings.TrimSpace(row.SKUCode))
		if existing, ok := existingByCode[codeKey]; ok {
			nextActive[existing.ID] = row.IsActive
		}
	}

	for _, existing := range existingRows {
		// 删除的行一律校验（与单规格收敛路径一致）；保留的行仅在由启用变为停用时校验。
		if active, kept := nextActive[existing.ID]; kept && (!existing.IsActive || active) {
			continue
		}
		if err := ensureSKURemovable(cardSecretRepo, productID, fulfillmentType, existing); err != nil {
			return err
		}
	}
	return nil
}

func derefStock(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

// applySKUCosts 在写事务前按同一汇率折算整批规格。
func (s *WriteService) applySKUCosts(inputs []ProductSKUInput, isGPT bool) error {
	for i := range inputs {
		input := &inputs[i]
		if !isGPT {
			if input.CostUSDT != nil {
				return productcontract.ErrProductPriceInvalid
			}
			continue
		}
		if input.CostUSDT == nil {
			return productcontract.ErrProductPriceInvalid
		}
		cost := *input.CostUSDT
		if !cost.IsPositive() || !cost.Equal(cost.Round(2)) {
			return productcontract.ErrProductPriceInvalid
		}
	}
	return nil
}
