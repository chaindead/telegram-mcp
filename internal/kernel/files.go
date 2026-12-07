// The upload, download and export folders.

package kernel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
)

const DefaultUploadMaxMB = 50

// SetUploadDir sets the only folder files may be sent from and the size cap.
func (c *Client) SetUploadDir(dir string, maxMB int) {
	c.uploadDir = dir
	if maxMB <= 0 {
		maxMB = DefaultUploadMaxMB
	}
	c.UploadMax = int64(maxMB) << 20
}

// UploadRoot returns the real path of the upload folder, creating it if needed.
func (c *Client) UploadRoot() (string, error) {
	if c.uploadDir == "" {
		return "", errors.New("upload folder is not configured (TG_UPLOAD_DIR)")
	}
	if err := os.MkdirAll(c.uploadDir, 0700); err != nil {
		return "", fmt.Errorf("upload folder: %w", err)
	}
	return filepath.EvalSymlinks(c.uploadDir)
}

type UploadFile struct {
	Path string
	Name string
	Size int64
}

// UploadPath resolves a file name relative to the upload folder and checks
// that it really is a regular file inside it, within the size cap.
func (c *Client) UploadPath(name string) (UploadFile, error) {
	root, err := c.UploadRoot()
	if err != nil {
		return UploadFile{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return UploadFile{}, errors.New("file is empty")
	}
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return UploadFile{}, fmt.Errorf("file %q not found in the upload folder (see tg_list_upload_files)", name)
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return UploadFile{}, fmt.Errorf("refused: %q is outside the upload folder", name)
	}
	fi, err := os.Stat(real)
	if err != nil {
		return UploadFile{}, err
	}
	if !fi.Mode().IsRegular() {
		return UploadFile{}, fmt.Errorf("%q is not a regular file", name)
	}
	if fi.Size() == 0 {
		return UploadFile{}, fmt.Errorf("%q is empty", name)
	}
	if fi.Size() > c.UploadMax {
		return UploadFile{}, fmt.Errorf("%q is %s; the upload limit is %s (TG_UPLOAD_MAX_MB)", name, HumanSize(fi.Size()), HumanSize(c.UploadMax))
	}
	return UploadFile{Path: real, Name: filepath.Base(real), Size: fi.Size()}, nil
}

func NewUploader(api *tg.Client) *uploader.Uploader {
	return uploader.NewUploader(api).WithPartSize(uploader.MaximumPartSize).WithThreads(4)
}

// minUploadSpeed is the slowest upload UploadTimeout allows for: well below
// the part limit, so a slow network still finishes.
const minUploadSpeed = 1 << 20 // bytes per second

// UploadTimeout is the time a call that uploads size bytes may take: the
// usual call timeout plus the upload at minUploadSpeed (a 2 GB file gets
// about 35 minutes).
func UploadTimeout(size int64) time.Duration {
	if size < 0 {
		size = 0
	}
	return CallTimeout + time.Duration(size/minUploadSpeed)*time.Second
}

const ExportTimeout = 15 * time.Minute

// SetExportDir sets the folder export files are written to.
func (c *Client) SetExportDir(dir string) { c.ExportDir = dir }

// ExportPath keeps the file inside the export folder.
func ExportPath(dir, name string) (string, error) {
	if dir == "" {
		return "", errors.New("export folder is not configured")
	}
	clean := filepath.Base(filepath.Clean(name))
	if clean != name || clean == "." || clean == ".." || strings.HasPrefix(clean, ".") {
		return "", fmt.Errorf("file must be a plain file name, got %q", name)
	}
	return filepath.Join(dir, clean), nil
}

func HumanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
