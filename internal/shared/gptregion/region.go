package gptregion

import "strings"

func Currency(region string) string {
	switch region {
	case "PH":
		return "PHP"
	case "CL":
		return "CLP"
	case "US":
		return "USD"
	case "EG":
		return "EGP"
	}
	return ""
}

func Plan(values map[string]any) (plan, region, currency string, valid bool) {
	plan, _ = values["plan_id"].(string)
	region, _ = values["region_code"].(string)
	currency, _ = values["currency"].(string)
	plan = strings.TrimSpace(plan)
	region = strings.ToUpper(strings.TrimSpace(region))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	return plan, region, currency, plan != "" && currency != "" && Currency(region) == currency
}
