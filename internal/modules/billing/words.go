package billing

import (
	"strconv"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

var (
	wordOnes = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten",
		"Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
	wordTens = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}
)

// AmountInWords spells paise the Indian way (lakh/crore), as printed on a
// GST invoice: 1234050 -> "Rupees Twelve Thousand Three Hundred Forty and Fifty Paise Only".
func AmountInWords(p domain.Paise) string {
	prefix := "Rupees "
	if p < 0 {
		prefix, p = "Minus Rupees ", -p
	}
	s := prefix + indianWords(p/100)
	if ps := p % 100; ps > 0 {
		s += " and " + indianWords(ps) + " Paise"
	}
	return s + " Only"
}

// indianWords spells a non-negative integer with crore / lakh / thousand groups.
func indianWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	parts := []string{}
	if c := n / 1_00_00_000; c > 0 {
		parts = append(parts, indianWords(c)+" Crore")
		n %= 1_00_00_000
	}
	for _, g := range []struct {
		div  int64
		name string
	}{{1_00_000, "Lakh"}, {1_000, "Thousand"}, {100, "Hundred"}} {
		if q := n / g.div; q > 0 {
			parts = append(parts, below100(q)+" "+g.name)
			n %= g.div
		}
	}
	if n > 0 {
		parts = append(parts, below100(n))
	}
	return strings.Join(parts, " ")
}

func below100(n int64) string {
	if n < 20 {
		return wordOnes[n]
	}
	if n%10 == 0 {
		return wordTens[n/10]
	}
	return wordTens[n/10] + " " + wordOnes[n%10]
}

// formatINR renders paise with Indian digit grouping: 123456789 -> "12,34,567.89".
func formatINR(p domain.Paise) string {
	sign := ""
	if p < 0 {
		sign, p = "-", -p
	}
	r := strconv.FormatInt(p/100, 10)
	if len(r) > 3 {
		head, tail := r[:len(r)-3], r[len(r)-3:]
		groups := []string{}
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		groups = append([]string{head}, groups...)
		r = strings.Join(groups, ",") + "," + tail
	}
	ps := strconv.FormatInt(p%100, 10)
	if len(ps) == 1 {
		ps = "0" + ps
	}
	return sign + r + "." + ps
}

// formatRupees renders whole-rupee amounts without paise when there are none: 45000 -> "450".
func formatRupees(p domain.Paise) string {
	s := formatINR(p)
	return strings.TrimSuffix(s, ".00")
}

// formatRate renders basis points as a percentage: 500 -> "5%", 250 -> "2.5%".
func formatRate(bp int) string {
	s := strconv.FormatFloat(float64(bp)/100, 'f', -1, 64)
	return s + "%"
}
