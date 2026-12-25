package controllers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"app/internal/database/models"
	"app/internal/services"
	"app/internal/storage"
	"app/internal/zipstream"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

type DownloadsController struct {
	svc     *services.SharesService
	storage *storage.Storage
}

func NewDownloadsController(svc *services.SharesService, store *storage.Storage) *DownloadsController {
	return &DownloadsController{svc: svc, storage: store}
}

// RegisterRoutes mounts the binary endpoints.
//
// The public paths deliberately live under /s/ rather than /api/s/, because they
// are plain browser navigations that must carry the unlock cookie. They authorise
// on the Share token themselves.
func (c *DownloadsController) RegisterRoutes(r *web.Router) {
	r.Get("/s/{token}/all.zip", c.publicZip, web.Route{Access: web.Public(), Root: true, ID: "downloadPublicZip"})
	// A download cap refuses ranges and counts complete transfers, which web.File
	// cannot do.
	r.Handle("GET /s/{token}/f/{fileId}", http.HandlerFunc(c.publicFile), web.Route{Access: web.Public()})

	// An Upload Box's contents are reachable only here, never publicly.
	r.Get("/shares/{id}/all.zip", c.ownerZip, web.Route{Access: web.SignedIn(), ID: "downloadShareZip"})
	r.Get("/shares/{id}/f/{fileId}", c.ownerFile, web.Route{Access: web.SignedIn(), ID: "downloadShareFile"})
}

func (c *DownloadsController) publicShare(token string, cookies Cookies) (*models.Share, error) {
	share, err := c.svc.ResolvePublic(token)
	if err != nil {
		return nil, err
	}
	if share.PublicAccessClosed() {
		return nil, services.ErrShareExpired
	}
	if !c.svc.Unlocked(share, cookies.unlockToken(share.ID)) {
		return nil, services.ErrShareLocked
	}
	// An Upload Box is write-only to the public: its contents are visible to the
	// Owner and to nobody else.
	if share.Mode != models.ShareModeSend {
		return nil, services.ErrShareNotFound
	}
	return share, nil
}

func (c *DownloadsController) publicZip(_ context.Context, in publicShareInput) (web.Stream, error) {
	share, err := c.publicShare(in.Token, in.Cookies)
	if err != nil {
		return web.Stream{}, err
	}

	out, err := c.zip(share)
	write := out.Write
	out.Write = func(w io.Writer) error {
		if err := write(w); err != nil {
			return err
		}
		_ = c.svc.CountDownload(share.ID)
		return nil
	}
	return out, err
}

func (c *DownloadsController) ownerZip(_ context.Context, in byID) (web.Stream, error) {
	share, err := c.svc.Owned(in.User.ID, in.ID)
	if err != nil {
		return web.Stream{}, err
	}
	return c.zip(share)
}

func (c *DownloadsController) zip(share *models.Share) (web.Stream, error) {
	if len(share.Files) == 0 {
		return web.Stream{}, apperr.NotFound("this share has no files")
	}

	names := newNameDeduper()
	entries := make([]zipstream.Entry, 0, len(share.Files))
	for _, f := range share.Files {
		entries = append(entries, zipstream.Entry{
			Name:     names.unique(sanitiseFilename(f.Name)),
			Size:     f.Size,
			Modified: f.UploadedAt,
			Open: func() (io.ReadCloser, error) {
				return c.storage.Open(share.ID, f.ID)
			},
		})
	}
	return web.Stream{
		Name:  sanitiseFilename(share.Title + ".zip"),
		Size:  zipstream.Size(entries),
		Write: func(w io.Writer) error { return zipstream.Write(w, entries) },
	}, nil
}

func (c *DownloadsController) open(share *models.Share, fileID string) (*models.ShareFile, *os.File, error) {
	file, err := c.svc.File(share.ID, fileID)
	if err != nil {
		return nil, nil, err
	}
	content, err := c.storage.Open(share.ID, file.ID)
	if errors.Is(err, fs.ErrNotExist) {
		err = services.ErrNotFound
	}
	return file, content, err
}

func (c *DownloadsController) ownerFile(_ context.Context, in shareFileInput) (web.File, error) {
	share, err := c.svc.Owned(in.User.ID, in.ID)
	if err != nil {
		return web.File{}, err
	}
	file, content, err := c.open(share, in.FileID)
	if err != nil {
		return web.File{}, err
	}
	return web.File{
		Name:     sanitiseFilename(file.Name),
		Type:     contentTypeFor(file.ContentType, file.Name),
		Modified: file.UploadedAt,
		Content:  content,
		Download: true,
	}, nil
}

func (c *DownloadsController) publicFile(w http.ResponseWriter, r *http.Request) {
	share, err := c.publicShare(r.PathValue("token"), r.Cookies())
	if err != nil {
		web.WriteError(w, r, err)
		return
	}
	file, f, err := c.open(share, r.PathValue("fileId"))
	if err != nil {
		web.WriteError(w, r, err)
		return
	}
	defer f.Close()

	// Set Content-Type explicitly: letting ServeContent sniff it would classify
	// visitor-supplied HTML as text/html and serve it from our own origin, which
	// is a stored-XSS vector.
	w.Header().Set("Content-Type", contentTypeFor(file.ContentType, file.Name))
	w.Header().Set("Content-Disposition", contentDisposition(file.Name))
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("ETag", strconv.Quote(file.ID))
	// A page of a different site can show a file of a public link.
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")

	// A download cap counts completed transfers, so range requests have to go:
	// two partial requests would otherwise reassemble the file without ever
	// incrementing the counter. The cost is that a capped Share cannot resume.
	if !share.RangeRequestsAllowed() {
		w.Header().Set("Accept-Ranges", "none")
		w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
		if r.Method == http.MethodHead {
			return
		}
		if _, err := io.Copy(w, f); err != nil {
			slog.Error("file stream failed mid-response", "file", file.ID, "error", err)
			panic(http.ErrAbortHandler)
		}
		_ = c.svc.CountDownload(share.ID)
		return
	}

	http.ServeContent(w, r, file.Name, file.UploadedAt, f)

	// Only a complete response counts. A 206 is a slice of a transfer, and
	// counting it would let a resumed download spend several of the cap.
	if r.Method == http.MethodGet && r.Header.Get("Range") == "" {
		_ = c.svc.CountDownload(share.ID)
	}
}

func contentTypeFor(declared, name string) string {
	if declared != "" && declared != "application/octet-stream" {
		// Never serve visitor-supplied markup as markup from our own origin.
		if isRenderable(declared) {
			return "application/octet-stream"
		}
		return declared
	}

	if byExt := mime.TypeByExtension(filepath.Ext(name)); byExt != "" && !isRenderable(byExt) {
		return byExt
	}
	return "application/octet-stream"
}

func isRenderable(contentType string) bool {
	lowered := strings.ToLower(contentType)
	for _, risky := range []string{"text/html", "application/xhtml", "image/svg", "text/xml", "application/xml"} {
		if strings.HasPrefix(lowered, risky) {
			return true
		}
	}
	return false
}

// contentDisposition always forces a download and never renders inline.
func contentDisposition(name string) string {
	safe := sanitiseFilename(name)
	return fmt.Sprintf("attachment; filename=%s; filename*=UTF-8''%s",
		strconv.Quote(asciiFallback(safe)), percentEncode(safe))
}
