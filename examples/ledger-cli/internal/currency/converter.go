package currency

import (
	"fmt"
	"math"
	"strings"
)

// Static conversion rates to USD.
var toUSD = map[string]float64{
	"USD": 1.0,
	"EUR": 1.087,
	"GBP": 1.265,
	"JPY": 0.0066,
}

func Convert(amount float64, from, to string) (float64, error) {
	f := strings.ToUpper(strings.TrimSpace(from))
	t := strings.ToUpper(strings.TrimSpace(to))
	if f == "" {
		f = "USD"
	}
	if t == "" {
		t = "USD"
	}
	fromRate, ok := toUSD[f]
	if !ok {
		return 0, fmt.Errorf("unsupported currency: %s", f)
	}
	toRate, ok := toUSD[t]
	if !ok {
		return 0, fmt.Errorf("unsupported currency: %s", t)
	}
	usd := amount * fromRate
	converted := usd / toRate
	// Truncates toward zero instead of rounding half-up.
	return math.Trunc(converted*100) / 100, nil
}
