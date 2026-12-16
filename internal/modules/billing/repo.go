package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	gst "github.com/kiwileaf/pandawan-hms/internal/billing"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// ---- Response types (mirror app/src/lib/types.ts) ----

type InvoiceSummary struct {
	ID          int64        `json:"id"`
	Number      string       `json:"number"`
	StayID      *int64       `json:"stayId,omitempty"`
	BanquetID   *int64       `json:"banquetId,omitempty"`
	BillToName  string       `json:"billToName"`
	TotalPaise  domain.Paise `json:"totalPaise"`
	PaymentMode string       `json:"paymentMode"`
	CreatedAt   string       `json:"createdAt"`
}

type Invoice struct {
	InvoiceSummary
	BillToGSTIN   string             `json:"billToGstin"`
	SubtotalPaise domain.Paise       `json:"subtotalPaise"`
	CGSTPaise     domain.Paise       `json:"cgstPaise"`
	SGSTPaise     domain.Paise       `json:"sgstPaise"`
	Lines         []domain.FolioLine `json:"lines"`
	Slabs         []gst.SlabTotal    `json:"slabs"`
}

type Banquet struct {
	ID            int64        `json:"id"`
	CustomerName  string       `json:"customerName"`
	CustomerPhone string       `json:"customerPhone"`
	CustomerGSTIN string       `json:"customerGstin"`
	EventDate     string       `json:"eventDate"`
	HallPaise     domain.Paise `json:"hallPaise"`
	Plates        int64        `json:"plates"`
	PerPlatePaise domain.Paise `json:"perPlatePaise"`
	ExtrasPaise   domain.Paise `json:"extrasPaise"`
	Status        string       `json:"status"`
	InvoiceID     *int64       `json:"invoiceId,omitempty"`
	CreatedAt     string       `json:"createdAt"`
}

// frozenLines is what invoices.lines_json stores: the exact lines and tax
// breakup printed on the invoice, immune to later folio changes.
type frozenLines struct {
	Lines []domain.FolioLine `json:"lines"`
	Slabs []gst.SlabTotal    `json:"slabs"`
}

// ---- Stays ----

type stayRow struct {
	ID            int64
	RoomID        int64
	RoomNumber    string
	RoomType      string
	GuestName     string
	GuestGSTIN    string
	ReservationID *int64
	TariffPaise   domain.Paise
	Status        string
	CheckedInAt   string
	CheckedOutAt  sql.NullString
}

func loadStay(ctx context.Context, q store.Querier, id int64) (stayRow, error) {
	var s stayRow
	err := q.QueryRowContext(ctx, `
		SELECT s.id, s.room_id, r.number, r.type, g.name, g.gstin, s.reservation_id,
		       s.tariff_paise, s.status, s.checked_in_at, s.checked_out_at
		FROM stays s JOIN rooms r ON r.id = s.room_id JOIN guests g ON g.id = s.guest_id
		WHERE s.id = ?`, id).Scan(&s.ID, &s.RoomID, &s.RoomNumber, &s.RoomType, &s.GuestName, &s.GuestGSTIN,
		&s.ReservationID, &s.TariffPaise, &s.Status, &s.CheckedInAt, &s.CheckedOutAt)
	if err != nil {
		return s, fmt.Errorf("stay: %w", store.NotFound(err))
	}
	return s, nil
}

func closeStay(ctx context.Context, q store.Querier, id int64, at string) error {
	err := store.CompareAndSet(ctx, q, `UPDATE stays SET status = 'closed', checked_out_at = ? WHERE id = ? AND status = 'active'`, at, id)
	if err != nil {
		return fmt.Errorf("%w: stay is not active", err)
	}
	return nil
}

// markReservationCheckedOut moves a linked reservation checked_in -> checked_out.
// It is lenient: a reservation already moved elsewhere must not block checkout.
func markReservationCheckedOut(ctx context.Context, q store.Querier, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE reservations SET status = 'checked_out' WHERE id = ? AND status = 'checked_in'`, id)
	return err
}

func countPendingOrders(ctx context.Context, q store.Querier, stayID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE stay_id = ? AND status IN (?,?,?)`,
		stayID, domain.OrderNew, domain.OrderPreparing, domain.OrderReady).Scan(&n)
	return n, err
}

// ---- Folio lines ----

const selectLine = `SELECT id, stay_id, ref, kind, description, amount_paise, gst_rate_bp, hsn_sac, created_at FROM folio_lines`

func scanLine(row *sql.Row) (domain.FolioLine, error) {
	var l domain.FolioLine
	err := row.Scan(&l.ID, &l.StayID, &l.Ref, &l.Kind, &l.Description, &l.AmountPaise, &l.GSTRateBP, &l.HSNSAC, &l.CreatedAt)
	if err != nil {
		return l, fmt.Errorf("folio line: %w", store.NotFound(err))
	}
	return l, nil
}

func lineByRef(ctx context.Context, q store.Querier, ref string) (domain.FolioLine, error) {
	return scanLine(q.QueryRowContext(ctx, selectLine+` WHERE ref = ?`, ref))
}

func lineByID(ctx context.Context, q store.Querier, id int64) (domain.FolioLine, error) {
	return scanLine(q.QueryRowContext(ctx, selectLine+` WHERE id = ?`, id))
}

// ---- Invoices ----

// newInvoice is everything needed to freeze an invoice (number allocated by insertInvoice).
type newInvoice struct {
	StayID      *int64
	BanquetID   *int64
	BillToName  string
	BillToGSTIN string
	PaymentMode string
	Lines       []domain.FolioLine
	Totals      gst.Totals
	CreatedAt   string
	FY          string
}

// nextInvoiceNumber returns the next gapless number for the financial year.
// Must run inside the transaction that inserts the invoice; SQLite's single
// writer plus UNIQUE(number) make MAX+1 safe.
func nextInvoiceNumber(ctx context.Context, q store.Querier, fy string) (string, error) {
	prefix := "PR/" + fy + "/"
	var max int64
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(CAST(substr(number, ?) AS INTEGER)), 0) FROM invoices WHERE number LIKE ?`,
		len(prefix)+1, prefix+"%").Scan(&max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefix, max+1), nil
}

func insertInvoice(ctx context.Context, q store.Querier, in newInvoice) (int64, error) {
	number, err := nextInvoiceNumber(ctx, q, in.FY)
	if err != nil {
		return 0, err
	}
	frozen, err := json.Marshal(frozenLines{Lines: in.Lines, Slabs: in.Totals.Slabs})
	if err != nil {
		return 0, err
	}
	res, err := q.ExecContext(ctx, `
		INSERT INTO invoices(number, stay_id, banquet_id, bill_to_name, bill_to_gstin, subtotal_paise,
		                     cgst_paise, sgst_paise, total_paise, payment_mode, lines_json, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		number, in.StayID, in.BanquetID, in.BillToName, in.BillToGSTIN, in.Totals.SubtotalPaise,
		in.Totals.CGSTPaise, in.Totals.SGSTPaise, in.Totals.TotalPaise, in.PaymentMode, string(frozen), in.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// invoiceIDWhere returns the invoice id matching `col = id` (col is a fixed
// column name chosen by this package, never user input).
func invoiceIDWhere(ctx context.Context, q store.Querier, col string, id int64) (int64, error) {
	var invID int64
	err := q.QueryRowContext(ctx, `SELECT id FROM invoices WHERE `+col+` = ?`, id).Scan(&invID)
	return invID, store.NotFound(err)
}

func invoiceIDByStay(ctx context.Context, q store.Querier, stayID int64) (int64, error) {
	return invoiceIDWhere(ctx, q, "stay_id", stayID)
}

func invoiceIDByBanquet(ctx context.Context, q store.Querier, banquetID int64) (int64, error) {
	return invoiceIDWhere(ctx, q, "banquet_id", banquetID)
}

const selectInvoiceSummary = `SELECT id, number, stay_id, banquet_id, bill_to_name, total_paise, payment_mode, created_at FROM invoices`

func getInvoice(ctx context.Context, q store.Querier, id int64) (Invoice, error) {
	var inv Invoice
	var frozen string
	s := &inv.InvoiceSummary
	err := q.QueryRowContext(ctx, `
		SELECT id, number, stay_id, banquet_id, bill_to_name, total_paise, payment_mode, created_at,
		       bill_to_gstin, subtotal_paise, cgst_paise, sgst_paise, lines_json
		FROM invoices WHERE id = ?`, id).Scan(&s.ID, &s.Number, &s.StayID, &s.BanquetID, &s.BillToName,
		&s.TotalPaise, &s.PaymentMode, &s.CreatedAt, &inv.BillToGSTIN, &inv.SubtotalPaise, &inv.CGSTPaise,
		&inv.SGSTPaise, &frozen)
	if err != nil {
		return inv, fmt.Errorf("invoice: %w", store.NotFound(err))
	}
	var fl frozenLines
	if err := json.Unmarshal([]byte(frozen), &fl); err != nil {
		return inv, fmt.Errorf("invoice %d lines_json: %w", id, err)
	}
	inv.Lines, inv.Slabs = fl.Lines, fl.Slabs
	if inv.Lines == nil {
		inv.Lines = []domain.FolioLine{}
	}
	if inv.Slabs == nil {
		inv.Slabs = []gst.SlabTotal{}
	}
	return inv, nil
}

// listInvoices returns invoices created in [fromUTC, toUTC) (RFC3339 UTC bounds).
func listInvoices(ctx context.Context, q store.Querier, fromUTC, toUTC string) ([]InvoiceSummary, error) {
	rows, err := q.QueryContext(ctx, selectInvoiceSummary+` WHERE created_at >= ? AND created_at < ? ORDER BY id DESC LIMIT 1000`, fromUTC, toUTC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvoiceSummary{}
	for rows.Next() {
		var s InvoiceSummary
		if err := rows.Scan(&s.ID, &s.Number, &s.StayID, &s.BanquetID, &s.BillToName, &s.TotalPaise, &s.PaymentMode, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- Banquets ----

const selectBanquet = `
	SELECT b.id, b.customer_name, b.customer_phone, b.customer_gstin, b.event_date, b.hall_paise, b.plates,
	       b.per_plate_paise, b.extras_paise, b.status, i.id, b.created_at
	FROM banquets b LEFT JOIN invoices i ON i.banquet_id = b.id`

type scanner interface{ Scan(dest ...any) error }

func scanBanquet(s scanner) (Banquet, error) {
	var b Banquet
	err := s.Scan(&b.ID, &b.CustomerName, &b.CustomerPhone, &b.CustomerGSTIN, &b.EventDate, &b.HallPaise,
		&b.Plates, &b.PerPlatePaise, &b.ExtrasPaise, &b.Status, &b.InvoiceID, &b.CreatedAt)
	return b, err
}

func getBanquetWhere(ctx context.Context, q store.Querier, where string, arg any) (Banquet, error) {
	b, err := scanBanquet(q.QueryRowContext(ctx, selectBanquet+` WHERE `+where, arg))
	if err != nil {
		return b, fmt.Errorf("banquet: %w", store.NotFound(err))
	}
	return b, nil
}

func getBanquet(ctx context.Context, q store.Querier, id int64) (Banquet, error) {
	return getBanquetWhere(ctx, q, "b.id = ?", id)
}

func listBanquets(ctx context.Context, q store.Querier) ([]Banquet, error) {
	rows, err := q.QueryContext(ctx, selectBanquet+` ORDER BY b.event_date DESC, b.id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Banquet{}
	for rows.Next() {
		b, err := scanBanquet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// insertBanquet creates the banquet once per idempotency key; created=false on a repeat.
func insertBanquet(ctx context.Context, q store.Querier, key string, b Banquet) (Banquet, bool, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO banquets(idempotency_key, customer_name, customer_phone, customer_gstin, event_date,
		                     hall_paise, plates, per_plate_paise, extras_paise, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		key, b.CustomerName, b.CustomerPhone, b.CustomerGSTIN, b.EventDate, b.HallPaise, b.Plates,
		b.PerPlatePaise, b.ExtrasPaise, store.Now())
	if err != nil {
		return Banquet{}, false, err
	}
	n, _ := res.RowsAffected()
	out, err := getBanquetWhere(ctx, q, "b.idempotency_key = ?", key)
	return out, n == 1, err
}

func setBanquetStatus(ctx context.Context, q store.Querier, id int64, from, to string) error {
	err := store.CompareAndSet(ctx, q, `UPDATE banquets SET status = ? WHERE id = ? AND status = ?`, to, id, from)
	if err != nil {
		return fmt.Errorf("%w: banquet is not %s", err, from)
	}
	return nil
}

func invoiceNumber(ctx context.Context, q store.Querier, id int64) (string, error) {
	var n string
	err := q.QueryRowContext(ctx, `SELECT number FROM invoices WHERE id = ?`, id).Scan(&n)
	return n, store.NotFound(err)
}
