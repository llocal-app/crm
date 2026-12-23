package values

import (
	"math"
	"strconv"
	"strings"
)

var numbers = map[string][]any{
	"abs":      {math.Abs},
	"ceil":     {math.Ceil},
	"floor":    {math.Floor},
	"plus":     {func(a, b float64) float64 { return a + b }},
	"minus":    {func(a, b float64) float64 { return a - b }},
	"multiply": {func(a, b float64) float64 { return a * b }},
	"gt":       {func(a, b float64) bool { return a > b }},
	"gte":      {func(a, b float64) bool { return a >= b }},
	"lt":       {func(a, b float64) bool { return a < b }},
	"lte":      {func(a, b float64) bool { return a <= b }},
	"eq":       {func(a, b float64) bool { return a == b }},
	"divide": {func(a, b float64) any {
		if b == 0 {
			return unfit{}
		}
		return a / b
	}},
	"mod": {func(a, b float64) any {
		if b == 0 {
			return unfit{}
		}
		return math.Mod(a, b)
	}},
	"round": {math.Round, func(n float64, places int) float64 {
		by := math.Pow10(places)
		return math.Round(n*by) / by
	}},
	"format": {grouped},
}

func grouped(n float64, pattern string) any {
	whole, decimals, _ := strings.Cut(pattern, ".")
	if strings.Trim(pattern, "#0,.") != "" || len(pattern) > 100 {
		return unfit{}
	}
	text := strconv.FormatFloat(math.Abs(n), 'f', len(decimals), 64)
	digits, after, _ := strings.Cut(text, ".")
	digits = strings.Repeat("0", max(0, strings.Count(whole, "0")-len(digits))) + digits
	if at := strings.LastIndex(whole, ","); at >= 0 && at < len(whole)-1 {
		size := len(whole) - at - 1
		for i := len(digits) - size; i > 0; i -= size {
			digits = digits[:i] + "," + digits[i:]
		}
	}
	for strings.HasSuffix(decimals, "#") && strings.HasSuffix(after, "0") {
		decimals, after = decimals[:len(decimals)-1], after[:len(after)-1]
	}
	if after != "" {
		digits += "." + after
	}
	if n < 0 && strings.Trim(digits, "0.,") != "" {
		return "-" + digits
	}
	return digits
}
