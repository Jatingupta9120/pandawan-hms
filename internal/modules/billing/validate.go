package billing

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// paymentModeLabels is the set of valid payment modes (mirrors the
// invoices.payment_mode CHECK in schema.sql and PAYMENT_MODES in types.ts)
// with the label printed on the invoice.
var paymentModeLabels = map[string]string{
	"cash":   "Cash",
	"upi":    "UPI",
	"card":   "Card",
	"bank":   "Bank transfer",
	"credit": "Credit",
}

// gstinRe: 2-digit state code, PAN (5 letters, 4 digits, 1 letter), entity code, 'Z', checksum.
var gstinRe = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

const (
	maxAmountPaise  domain.Paise = 1_00_00_000_00 // ₹1 crore: sanity cap per amount
	maxPlates                    = 100_000
	maxTextLen                   = 200
	maxReasonLength              = 500
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalid}, args...)...)
}

func conflict(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrConflict}, args...)...)
}

func validPaymentMode(m string) error {
	if _, ok := paymentModeLabels[m]; !ok {
		return invalid("paymentMode must be one of cash, upi, card, bank, credit")
	}
	return nil
}

// normalizeGSTIN upper-cases and validates an optional GSTIN ("" is allowed).
func normalizeGSTIN(g string) (string, error) {
	g = strings.ToUpper(strings.TrimSpace(g))
	if g != "" && !gstinRe.MatchString(g) {
		return "", invalid("GSTIN %q is not valid (15 characters, e.g. 09ABCDE1234F1Z5)", g)
	}
	return g, nil
}

// requiredText trims s and checks it is present and at most max characters.
func requiredText(field, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("%s is required", field)
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalid("%s is too long (max %d characters)", field, max)
	}
	return s, nil
}

func validAmount(field string, p domain.Paise, allowZero bool) error {
	if p < 0 || (!allowZero && p == 0) || p > maxAmountPaise {
		if allowZero {
			return invalid("%s must be between 0 and ₹1,00,00,000", field)
		}
		return invalid("%s must be greater than 0 and at most ₹1,00,00,000", field)
	}
	return nil
}
