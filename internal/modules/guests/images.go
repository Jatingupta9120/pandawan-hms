package guests

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// MaxImageBytes caps KYC uploads (and OCR input).
const MaxImageBytes = 5 << 20

// ImageStore keeps KYC images by name. Swap for object storage without touching the service.
type ImageStore interface {
	Save(name string, data []byte) error
	Open(name string) (io.ReadCloser, error)
	Remove(name string) error
}

// imageKinds maps sniffed content types to the file extension we store.
var imageKinds = map[string]string{"image/jpeg": "jpg", "image/png": "png"}

// contentTypes is the reverse of imageKinds (derived, single source of truth).
var contentTypes = func() map[string]string {
	m := map[string]string{}
	for ct, ext := range imageKinds {
		m["."+ext] = ct
	}
	return m
}()

// sniffImage returns the extension for a JPEG/PNG by content (never by client-sent type).
func sniffImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", invalid("image is empty")
	}
	if len(data) > MaxImageBytes {
		return "", invalid("image too large (max 5 MB)")
	}
	ext, ok := imageKinds[http.DetectContentType(data)]
	if !ok {
		return "", invalid("image must be a JPEG or PNG")
	}
	return ext, nil
}

// safeName guards the filesystem against anything but names we generate.
var safeName = regexp.MustCompile(`^guest-\d+\.(jpg|png)$`)

// FileImageStore stores images as files in one directory (<DATA_DIR>/kyc).
type FileImageStore struct{ Dir string }

func (f FileImageStore) path(name string) (string, error) {
	if !safeName.MatchString(name) {
		return "", errors.Join(domain.ErrInvalid, errors.New("bad image name"))
	}
	return filepath.Join(f.Dir, name), nil
}

// Save writes atomically: temp file in the same dir, fsync, rename over the target.
func (f FileImageStore) Save(name string, data []byte) error {
	dst, err := f.path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(f.Dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.Dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func (f FileImageStore) Open(name string) (io.ReadCloser, error) {
	p, err := f.path(name)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, domain.ErrNotFound
	}
	return file, err
}

func (f FileImageStore) Remove(name string) error {
	p, err := f.path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
