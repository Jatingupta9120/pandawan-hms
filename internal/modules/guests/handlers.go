package guests

import (
	"errors"
	"io"
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
)

func (m *Module) search(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.Search(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) create(w http.ResponseWriter, r *http.Request) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in GuestInput
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	g, created, err := m.svc.Create(r.Context(), key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, g)
}

func (m *Module) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	d, err := m.svc.Get(r.Context(), id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, d)
}

func (m *Module) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in GuestInput
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	g, err := m.svc.Update(r.Context(), id, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, g)
}

func (m *Module) uploadKYC(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	data, err := readImagePart(w, r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	g, err := m.svc.SaveKYC(r.Context(), id, data)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, g)
}

func (m *Module) downloadKYC(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	rc, contentType, err := m.svc.OpenKYC(r.Context(), id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	defer rc.Close()
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-store") // personal ID document: never cache
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func (m *Module) ocr(w http.ResponseWriter, r *http.Request) {
	data, err := readImagePart(w, r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	res, err := m.svc.OCR(r.Context(), data)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
}

// readImagePart streams the multipart field "image" (max MaxImageBytes)
// without buffering other parts or spilling to temp files.
func readImagePart(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxImageBytes+64<<10) // + multipart overhead
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, invalid("multipart/form-data body with an 'image' field required")
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, invalid("'image' field required")
		}
		if err != nil {
			return nil, invalid("bad upload (max 5 MB): %v", err)
		}
		if part.FormName() != "image" {
			part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, MaxImageBytes+1))
		part.Close()
		if err != nil {
			return nil, invalid("bad upload (max 5 MB): %v", err)
		}
		return data, nil // size and type are checked by sniffImage
	}
}
