// Package config has the values that the operator sets in the environment.
package config

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/bwees/gusset/uploads"
	"github.com/bwees/gusset/web"
)

const defaultPort = 3000

type Config struct {
	Web           web.Config `envPrefix:"WEB_"`
	WebStaticPath string     `env:"WEB_STATIC_PATH"`

	// DatabaseDir and UploadDir are separate settings by design: blobs are bulk data
	// and must be able to live on different storage from the database.
	DatabaseDir string `env:"DATABASE_DIR" envDefault:"./data/db"`
	UploadDir   string `env:"UPLOAD_DIR" envDefault:"./data/uploads"`

	// PublicBaseURL is the externally reachable origin of this instance. When set,
	// Shares expose a second link built from it, so an instance reached over a
	// private network can still hand out URLs that work from outside. Unset is fully
	// supported: the UI then offers one link, and notifications omit theirs.
	PublicBaseURL BaseURL `env:"PUBLIC_BASE_URL"`

	// DefaultUserQuotaBytes is the per-account budget when a user has no override.
	// Zero means unlimited, which is the shipped default so a fresh single-user
	// install is not surprised by a ceiling.
	DefaultUserQuotaBytes int64 `env:"DEFAULT_USER_QUOTA_BYTES" envDefault:"0" minimum:"0"`

	// MaxUploadBytes caps a single file, independent of quotas. Zero means no limit.
	MaxUploadBytes int64 `env:"MAX_UPLOAD_BYTES" envDefault:"0" minimum:"0"`

	// PublicMaxRequestBytes is the largest request body the public origin accepts,
	// for deployments where a proxy imposes a limit of its own: Cloudflare rejects
	// anything over 100MB outright, and no amount of retrying gets past it.
	//
	// Zero, the default, means uploads are sent whole. It is deliberately scoped to
	// the public origin, because the private one is assumed to reach the instance
	// directly and every chunk boundary costs a round trip and, on network storage,
	// a forced flush.
	//
	// Set it below the proxy's own limit rather than equal to it: a proxy counts the
	// whole request, so a body sized exactly to the documented ceiling can still be
	// refused.
	PublicMaxRequestBytes int64 `env:"PUBLIC_MAX_REQUEST_BYTES" envDefault:"0" minimum:"0"`

	// ShareGracePeriod is how long blobs survive after a Share expires. Expiry
	// closes the public link; deletion of the data happens only after this window,
	// so an Upload Box that lapses before its Owner collects does not eat the files.
	ShareGracePeriod time.Duration `env:"SHARE_GRACE_PERIOD" envDefault:"168h" minimum:"1s"`

	// AbandonedUploadAfter must comfortably exceed any legitimate pause-and-resume.
	AbandonedUploadAfter time.Duration `env:"ABANDONED_UPLOAD_AFTER" envDefault:"48h" minimum:"1s"`

	SweepInterval time.Duration `env:"SWEEP_INTERVAL" envDefault:"1h" minimum:"1s"`
}

// Uploads keeps unfinished uploads beside the blobs, so that a complete one moves
// with a rename.
func (c Config) Uploads() uploads.Config {
	return uploads.Config{Dir: filepath.Join(c.UploadDir, "parts"), Keep: c.AbandonedUploadAfter}
}

// PublicWeb permits pages of the public origin, because a proxy that changes the
// Host header hides that such a page and the API have the same origin.
func (c Config) PublicWeb() web.Config {
	out := c.Web
	out.Port = defaultPort
	if origin := c.PublicBaseURL.origin(); origin != "" {
		out.Origins = append(slices.Clone(out.Origins), origin)
	}
	return out
}

// BaseURL is an address without a slash at the end, or empty.
type BaseURL string

func (u *BaseURL) UnmarshalText(text []byte) error {
	*u = BaseURL(strings.TrimRight(string(text), "/"))
	return nil
}

// Host is empty when the address is not complete.
func (u BaseURL) Host() string {
	parsed, err := url.Parse(string(u))
	if err != nil {
		return ""
	}
	return parsed.Host
}

// origin is empty for an address that no browser sends, because gusset does not
// start with such an origin.
func (u BaseURL) origin() string {
	parsed, err := url.Parse(string(u))
	notASCII := func(r rune) bool { return r > unicode.MaxASCII }
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" || strings.ContainsFunc(parsed.Host, notASCII) {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
