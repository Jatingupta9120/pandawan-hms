package guests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Service holds the guest CRM/KYC rules. SQL is in repo.go, HTTP in handlers.go.
type Service struct {
	st     *store.Store
	images ImageStore
	ocr    OCRProvider
}

func NewService(st *store.Store, images ImageStore, ocr OCRProvider) *Service {
	return &Service{st: st, images: images, ocr: ocr}
}

func (s *Service) Search(ctx context.Context, q string) ([]Guest, error) {
	recs, err := searchGuests(ctx, s.st.DB, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]Guest, len(recs))
	for i, r := range recs {
		out[i] = r.view()
	}
	return out, nil
}

// Create is idempotent twice over: a repeated Idempotency-Key returns the
// original guest, and an existing phone (natural key) returns that guest with
// its blank fields filled in. created=false in both cases.
func (s *Service) Create(ctx context.Context, key string, in GuestInput) (g Guest, created bool, err error) {
	var r record
	if err := apply(&r, in); err != nil {
		return Guest{}, false, err
	}
	err = s.st.InTx(ctx, func(tx *sql.Tx) error {
		if ex, err := getByKey(ctx, tx, key); err == nil {
			g = ex.view()
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if ex, err := getByPhone(ctx, tx, r.Phone); err == nil {
			fillBlanks(&ex, r)
			if err := updateGuest(ctx, tx, ex); err != nil {
				return err
			}
			g = ex.view()
			return claimKey(ctx, tx, ex.ID, key)
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		id, ok, err := insertGuest(ctx, tx, key, r)
		if err != nil {
			return err
		}
		var rec record
		if ok {
			rec, err = getGuest(ctx, tx, id)
		} else {
			rec, err = getByKey(ctx, tx, key)
		}
		g, created = rec.view(), ok
		return err
	})
	return g, created, err
}

func (s *Service) Get(ctx context.Context, id int64) (GuestDetail, error) {
	r, err := getGuest(ctx, s.st.DB, id)
	if err != nil {
		return GuestDetail{}, err
	}
	stays, err := staysForGuest(ctx, s.st.DB, id)
	if err != nil {
		return GuestDetail{}, err
	}
	return GuestDetail{Guest: r.view(), Stays: stays}, nil
}

// Update applies a partial change (same validation as create). Changing the
// phone to one another guest already has is a 409.
func (s *Service) Update(ctx context.Context, id int64, in GuestInput) (g Guest, err error) {
	err = s.st.InTx(ctx, func(tx *sql.Tx) error {
		r, err := getGuest(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := apply(&r, in); err != nil {
			return err
		}
		taken, err := phoneTakenByOther(ctx, tx, r.Phone, id)
		if err != nil {
			return err
		}
		if taken {
			return errors.Join(domain.ErrConflict, errors.New("another guest already has this phone number"))
		}
		if err := updateGuest(ctx, tx, r); err != nil {
			return err
		}
		g = r.view()
		return nil
	})
	return g, err
}

// SaveKYC stores the ID image as guest-<id>.<ext>. Re-uploading overwrites (idempotent).
func (s *Service) SaveKYC(ctx context.Context, id int64, data []byte) (Guest, error) {
	ext, err := sniffImage(data)
	if err != nil {
		return Guest{}, err
	}
	r, err := getGuest(ctx, s.st.DB, id)
	if err != nil {
		return Guest{}, err
	}
	name := fmt.Sprintf("guest-%d.%s", id, ext)
	if err := s.images.Save(name, data); err != nil {
		return Guest{}, err
	}
	if err := setImage(ctx, s.st.DB, id, name); err != nil {
		return Guest{}, err
	}
	if r.IDImage != "" && r.IDImage != name {
		_ = s.images.Remove(r.IDImage) // old JPEG replaced by a PNG or vice versa
	}
	r.IDImage = name
	return r.view(), nil
}

// OpenKYC returns the guest's ID image and its content type. Caller closes it.
func (s *Service) OpenKYC(ctx context.Context, id int64) (io.ReadCloser, string, error) {
	r, err := getGuest(ctx, s.st.DB, id)
	if err != nil {
		return nil, "", err
	}
	if r.IDImage == "" {
		return nil, "", errors.Join(domain.ErrNotFound, errors.New("no ID image uploaded"))
	}
	rc, err := s.images.Open(r.IDImage)
	if err != nil {
		return nil, "", err
	}
	return rc, contentTypes[filepath.Ext(r.IDImage)], nil
}

// OCR runs the configured provider, then fills/masks ID fields from the raw text.
func (s *Service) OCR(ctx context.Context, data []byte) (OcrResult, error) {
	if _, err := sniffImage(data); err != nil {
		return OcrResult{}, err
	}
	res, err := s.ocr.Extract(ctx, data)
	if err != nil {
		return OcrResult{}, err
	}
	return enrichOCR(res), nil
}
