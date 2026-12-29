package payment

import "github.com/shopspring/decimal"

// Plan is a server-side offer. Telegram callbacks carry only the term and method ID.
type Plan struct {
	Months, Days, Discount int
	basePrice              decimal.Decimal
}

func Plans(unitDays int, basePrice decimal.Decimal) []Plan {
	return []Plan{
		{1, unitDays, 0, basePrice},
		{3, 3 * unitDays, 10, basePrice},
		{6, 6 * unitDays, 15, basePrice},
		{12, 12 * unitDays, 20, basePrice},
	}
}

// Price uses the configured tariff for the method's currency. There is no FX conversion.
func (p Plan) Price(method Method) decimal.Decimal {
	price := p.basePrice
	if method.UnitPrice.IsPositive() {
		price = method.UnitPrice
	}
	return price.Mul(decimal.NewFromInt(int64(p.Months * (100 - p.Discount)))).Shift(-2).Round(2)
}
