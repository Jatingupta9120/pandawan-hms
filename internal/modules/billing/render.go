package billing

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"html/template"
)

//go:embed invoice.html
var invoiceTemplateSrc string

var invoiceTemplate = template.Must(template.New("invoice").
	Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).
	Parse(invoiceTemplateSrc))

// stateNames maps GST state codes to names for "place of supply".
var stateNames = map[string]string{"09": "Uttar Pradesh"}

type invoiceView struct {
	HotelName, HotelAddress, HotelGSTIN, StateCode string
	PlaceOfSupply                                  string
	Number, Date                                   string
	BillToName, BillToGSTIN                        string
	Details                                        []string
	Lines                                          []lineView
	Slabs                                          []slabView
	Subtotal, CGST, SGST, Total                    string
	Words                                          string
	PaymentMode                                    string
}

type lineView struct{ Description, HSNSAC, Rate, Taxable string }

type slabView struct{ Rate, HalfRate, Taxable, CGST, SGST string }

// renderInvoice builds the printable A4 tax invoice for invoice id.
func (m *Module) renderInvoice(ctx context.Context, id int64) ([]byte, error) {
	db := m.d.Store.DB
	inv, err := getInvoice(ctx, db, id)
	if err != nil {
		return nil, err
	}
	cfg := m.d.Config
	state := stateNames[cfg.StateCode]
	if state == "" {
		state = "State code"
	}
	v := invoiceView{
		HotelName: cfg.HotelName, HotelAddress: cfg.HotelAddress, HotelGSTIN: cfg.HotelGSTIN, StateCode: cfg.StateCode,
		PlaceOfSupply: fmt.Sprintf("%s (%s)", state, cfg.StateCode),
		Number:        inv.Number, Date: displayISTDate(inv.CreatedAt),
		BillToName: inv.BillToName, BillToGSTIN: inv.BillToGSTIN,
		Subtotal: formatINR(inv.SubtotalPaise), CGST: formatINR(inv.CGSTPaise), SGST: formatINR(inv.SGSTPaise),
		Total: formatINR(inv.TotalPaise), Words: AmountInWords(inv.TotalPaise),
		PaymentMode: paymentModeLabels[inv.PaymentMode],
	}
	switch {
	case inv.StayID != nil:
		st, err := loadStay(ctx, db, *inv.StayID)
		if err != nil {
			return nil, err
		}
		v.Details = append(v.Details, fmt.Sprintf("Room %s (%s)", st.RoomNumber, st.RoomType),
			"Check-in: "+displayISTDate(st.CheckedInAt))
		if st.CheckedOutAt.Valid {
			v.Details = append(v.Details, "Check-out: "+displayISTDate(st.CheckedOutAt.String))
		}
	case inv.BanquetID != nil:
		b, err := getBanquet(ctx, db, *inv.BanquetID)
		if err != nil {
			return nil, err
		}
		v.Details = append(v.Details, "Banquet on "+displayEventDate(b.EventDate), "Phone: "+b.CustomerPhone)
	}
	for _, l := range inv.Lines {
		v.Lines = append(v.Lines, lineView{Description: l.Description, HSNSAC: l.HSNSAC,
			Rate: formatRate(l.GSTRateBP), Taxable: formatINR(l.AmountPaise)})
	}
	for _, s := range inv.Slabs {
		v.Slabs = append(v.Slabs, slabView{Rate: formatRate(s.RateBP), HalfRate: formatRate(s.RateBP / 2),
			Taxable: formatINR(s.TaxablePaise), CGST: formatINR(s.CGSTPaise), SGST: formatINR(s.SGSTPaise)})
	}
	var buf bytes.Buffer
	if err := invoiceTemplate.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
