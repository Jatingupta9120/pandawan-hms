// Package guests — Guest CRM & KYC. See docs/API.md section "guests".
//
// Layout: repo.go (SQL), validate.go + service.go (rules), images.go (KYC
// file storage), ocr.go (OCR provider + ID-number parser), handlers.go (HTTP).
// upsert.go holds NormalizePhone / FindOrCreateByPhone used by other modules.
package guests

import (
	"path/filepath"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

type Module struct{ svc *Service }

func NewModule(d modules.Deps) *Module {
	images := FileImageStore{Dir: filepath.Join(d.Config.DataDir, "kyc")}
	return &Module{svc: NewService(d.Store, images, newOCRProvider())}
}

// Register wires the routes. All are front-desk only (owner always allowed);
// KYC images are never reachable from public routes.
func (m *Module) Register(r *httpapi.Router) {
	fd := domain.RoleFrontDesk
	r.Staff("GET /api/guests", m.search, fd)
	r.Staff("POST /api/guests", m.create, fd)
	r.Staff("GET /api/guests/{id}", m.get, fd)
	r.Staff("PATCH /api/guests/{id}", m.update, fd)
	r.Staff("POST /api/guests/{id}/kyc", m.uploadKYC, fd)
	r.Staff("GET /api/guests/{id}/kyc", m.downloadKYC, fd)
	r.Staff("POST /api/kyc/ocr", m.ocr, fd)
}
