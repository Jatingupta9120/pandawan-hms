package guests

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// IDTypes is the single list of accepted KYC document types (mirrors ID_TYPES in types.ts).
var IDTypes = []string{"aadhaar", "passport", "dl", "voter"}

const (
	maxName     = 100
	maxEmail    = 120
	maxAddress  = 300
	maxIDNumber = 30
)

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	// GSTIN: 2-digit state + 10-char PAN + entity digit + 'Z' + checksum char.
	gstinRe    = regexp.MustCompile(`^\d{2}[A-Z]{5}\d{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)
	idNumberRe = regexp.MustCompile(`^[A-Za-z0-9 /-]+$`)
	// maskedAadhaarRe is the only Aadhaar form we ever store.
	maskedAadhaarRe = regexp.MustCompile(`^XXXX XXXX \d{4}$`)
)

func invalid(msg string, args ...any) error {
	return errors.Join(domain.ErrInvalid, fmt.Errorf(msg, args...))
}

func validIDType(t string) bool {
	if t == "" {
		return true
	}
	for _, v := range IDTypes {
		if v == t {
			return true
		}
	}
	return false
}

// MaskAadhaar returns "XXXX XXXX 1234" for a 12-digit Aadhaar (spaces/dashes
// allowed) or an already-masked value; ok=false otherwise. Per UIDAI guidance
// we never store the full number.
func MaskAadhaar(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if maskedAadhaarRe.MatchString(s) {
		return s, true
	}
	digits := strings.NewReplacer(" ", "", "-", "").Replace(s)
	if len(digits) != 12 || strings.Trim(digits, "0123456789") != "" {
		return "", false
	}
	return "XXXX XXXX " + digits[8:], true
}

// apply merges in into r (only sent fields) and normalises/validates the result.
func apply(r *record, in GuestInput) error {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&r.Name, in.Name)
	set(&r.Email, in.Email)
	set(&r.Address, in.Address)
	set(&r.IDType, in.IDType)
	set(&r.IDNumber, in.IDNumber)
	set(&r.GSTIN, in.GSTIN)
	if in.Phone != nil {
		r.Phone = NormalizePhone(*in.Phone)
		if r.Phone == "" {
			return invalid("phone must be a valid 10-digit Indian mobile number")
		}
	}
	return normalize(r)
}

// normalize validates every field of r and canonicalises it in place
// (lower-case email, upper-case GSTIN/ID, masked Aadhaar).
func normalize(r *record) error {
	switch {
	case r.Name == "" || len(r.Name) > maxName:
		return invalid("name is required (max %d chars)", maxName)
	case r.Phone == "":
		return invalid("phone must be a valid 10-digit Indian mobile number")
	case len(r.Address) > maxAddress:
		return invalid("address too long (max %d chars)", maxAddress)
	case !validIDType(r.IDType):
		return invalid("idType must be one of %s", strings.Join(IDTypes, ", "))
	}
	r.Email = strings.ToLower(r.Email)
	if r.Email != "" && (len(r.Email) > maxEmail || !emailRe.MatchString(r.Email)) {
		return invalid("invalid email")
	}
	r.GSTIN = strings.ToUpper(r.GSTIN)
	if r.GSTIN != "" && !gstinRe.MatchString(r.GSTIN) {
		return invalid("invalid GSTIN (15 characters, e.g. 09AAAAA0000A1Z5)")
	}
	if r.IDNumber == "" {
		return nil
	}
	if r.IDType == "aadhaar" {
		m, ok := MaskAadhaar(r.IDNumber)
		if !ok {
			return invalid("Aadhaar number must be 12 digits")
		}
		r.IDNumber = m
		return nil
	}
	r.IDNumber = strings.ToUpper(r.IDNumber)
	if len(r.IDNumber) > maxIDNumber || !idNumberRe.MatchString(r.IDNumber) {
		return invalid("invalid idNumber")
	}
	return nil
}

// fillBlanks copies fields from in into existing only where existing is empty
// (same-phone dedupe on create). The ID type/number pair moves together.
func fillBlanks(existing *record, in record) {
	fill := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	fill(&existing.Email, in.Email)
	fill(&existing.Address, in.Address)
	fill(&existing.GSTIN, in.GSTIN)
	if existing.IDNumber == "" && in.IDNumber != "" {
		existing.IDType, existing.IDNumber = in.IDType, in.IDNumber
	} else if existing.IDType == "" && existing.IDNumber == "" {
		existing.IDType = in.IDType
	}
}
