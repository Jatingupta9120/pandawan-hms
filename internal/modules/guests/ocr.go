package guests

import (
	"context"
	"regexp"
	"strings"
)

// OCRProvider extracts KYC fields from an ID-card photo.
//
// Plugging in a real provider (e.g. Google Cloud Vision DOCUMENT_TEXT_DETECTION,
// AWS Textract or a self-hosted Tesseract):
//  1. Implement Extract in a new file (e.g. ocr_vision.go): send the image,
//     put the full detected text in OcrResult.RawText. Filling Name/Address is
//     optional; the module runs ParseIDText on RawText to fill IDType/IDNumber
//     when the provider leaves them empty, and always masks Aadhaar numbers.
//  2. Construct its API client once (credentials from config/env) and select
//     it in newOCRProvider below; nothing else in the module changes.
//  3. Respect the request context (timeouts) and never log the image or text:
//     it is personal data.
type OCRProvider interface {
	Extract(ctx context.Context, image []byte) (OcrResult, error)
}

// NoopOCR is the MVP provider: it returns empty fields, and the app falls
// back to manual entry.
type NoopOCR struct{}

func (NoopOCR) Extract(context.Context, []byte) (OcrResult, error) { return OcrResult{}, nil }

// newOCRProvider picks the OCR provider for this deployment.
func newOCRProvider() OCRProvider { return NoopOCR{} }

// IDMatch is an ID number found in OCR text. Kind is one of IDTypes, or "pan"
// (PAN is detected but is not an accepted stay ID type).
type IDMatch struct {
	Kind   string
	Number string // Aadhaar is always returned masked: XXXX XXXX 1234
}

// aadhaarRe matches 12 digits, optionally spaced/dashed 4-4-4. Aadhaar never starts with 0 or 1.
var aadhaarRe = regexp.MustCompile(`\b[2-9]\d{3}[ -]?\d{4}[ -]?\d{4}\b`)

// Patterns are tried in order; the first hit wins.
var idPatterns = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"aadhaar", aadhaarRe},
	{"pan", regexp.MustCompile(`\b[A-Z]{5}\d{4}[A-Z]\b`)},
	{"voter", regexp.MustCompile(`\b[A-Z]{3}\d{7}\b`)},
	{"dl", regexp.MustCompile(`\b[A-Z]{2}[ -]?\d{2}[ -]?(?:19|20)\d{2}[ -]?\d{7}\b`)},
	{"passport", regexp.MustCompile(`\b[A-Z][1-9]\d{6}\b`)},
}

// ParseIDText finds an Aadhaar, PAN, voter, DL or passport number in raw OCR text.
// ok=false when nothing recognisable is present.
func ParseIDText(text string) (IDMatch, bool) {
	text = strings.ToUpper(text)
	for _, p := range idPatterns {
		m := p.re.FindString(text)
		if m == "" {
			continue
		}
		if p.kind == "aadhaar" {
			masked, _ := MaskAadhaar(m)
			return IDMatch{Kind: p.kind, Number: masked}, true
		}
		return IDMatch{Kind: p.kind, Number: m}, true
	}
	return IDMatch{}, false
}

// enrichOCR fills IDType/IDNumber from RawText when the provider did not, and
// guarantees an Aadhaar number is only ever returned masked.
func enrichOCR(res OcrResult) OcrResult {
	if res.IDNumber == "" {
		if m, ok := ParseIDText(res.RawText); ok && validIDType(m.Kind) {
			res.IDType, res.IDNumber = m.Kind, m.Number
		}
	}
	if !validIDType(res.IDType) {
		res.IDType = ""
	}
	if res.IDType == "aadhaar" {
		masked, ok := MaskAadhaar(res.IDNumber)
		if !ok {
			masked = ""
		}
		res.IDNumber = masked
	}
	// Never echo a full Aadhaar number found anywhere in the raw text.
	res.RawText = aadhaarRe.ReplaceAllStringFunc(res.RawText, func(s string) string {
		m, _ := MaskAadhaar(s)
		return m
	})
	return res
}
