package guests

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// phoneRe accepts a 10-digit Indian mobile number (after stripping +91 / spaces).
var phoneRe = regexp.MustCompile(`^[6-9]\d{9}$`)

// NormalizePhone strips spaces, dashes and a +91/91/0 prefix; returns "" if invalid.
func NormalizePhone(p string) string {
	p = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(p)
	p = strings.TrimPrefix(p, "+")
	if len(p) == 12 && strings.HasPrefix(p, "91") {
		p = p[2:]
	} else if len(p) == 11 && strings.HasPrefix(p, "0") {
		p = p[1:]
	}
	if !phoneRe.MatchString(p) {
		return ""
	}
	return p
}

// Basic is the minimum needed to find-or-create a guest (booking widget, quick check-in).
type Basic struct {
	Name  string
	Phone string
	Email string
}

// FindOrCreateByPhone returns the guest id for this phone, creating the guest
// if new. Phone is the natural key, so repeats never create duplicates.
// Used by the guests module and the public booking widget (booking module).
// Keep this signature stable.
func FindOrCreateByPhone(ctx context.Context, q store.Querier, in Basic) (int64, error) {
	phone := NormalizePhone(in.Phone)
	name := strings.TrimSpace(in.Name)
	if phone == "" || name == "" {
		return 0, errors.Join(domain.ErrInvalid, errors.New("name and a valid 10-digit mobile number are required"))
	}
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM guests WHERE phone = ? ORDER BY id LIMIT 1`, phone).Scan(&id)
	if err == nil {
		if in.Email != "" {
			_, err = q.ExecContext(ctx, `UPDATE guests SET email = ? WHERE id = ? AND email = ''`, strings.TrimSpace(in.Email), id)
		}
		return id, err
	}
	if store.NotFound(err) != domain.ErrNotFound {
		return 0, err
	}
	res, err := q.ExecContext(ctx, `INSERT INTO guests(name, phone, email, created_at) VALUES (?,?,?,?)`,
		name, phone, strings.TrimSpace(in.Email), store.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
