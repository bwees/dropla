// Package config has the values that the operator sets in the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/bwees/gusset/web"
)

type Config struct {
	Port          string   `env:"PORT" envDefault:"3000"`
	WebStaticPath string   `env:"WEB_STATIC_PATH"`
	WebOrigins    []string `env:"WEB_ORIGINS"`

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
	DefaultUserQuotaBytes int64 `env:"DEFAULT_USER_QUOTA_BYTES" envDefault:"0"`

	// MaxUploadBytes caps a single file, independent of quotas. Zero means no limit.
	MaxUploadBytes int64 `env:"MAX_UPLOAD_BYTES" envDefault:"0"`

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
	PublicMaxRequestBytes int64 `env:"PUBLIC_MAX_REQUEST_BYTES" envDefault:"0"`

	// ShareGracePeriod is how long blobs survive after a Share expires. Expiry
	// closes the public link; deletion of the data happens only after this window,
	// so an Upload Box that lapses before its Owner collects does not eat the files.
	ShareGracePeriod time.Duration `env:"SHARE_GRACE_PERIOD" envDefault:"168h"`

	// AbandonedUploadAfter must comfortably exceed any legitimate pause-and-resume.
	AbandonedUploadAfter time.Duration `env:"ABANDONED_UPLOAD_AFTER" envDefault:"48h"`

	SweepInterval time.Duration `env:"SWEEP_INTERVAL" envDefault:"1h"`
}

func (c Config) Validate() error {
	var errs []error
	for name, value := range map[string]int64{
		"DEFAULT_USER_QUOTA_BYTES": c.DefaultUserQuotaBytes,
		"MAX_UPLOAD_BYTES":         c.MaxUploadBytes,
		"PUBLIC_MAX_REQUEST_BYTES": c.PublicMaxRequestBytes,
	} {
		if value < 0 {
			errs = append(errs, fmt.Errorf("%s must not be below zero", name))
		}
	}
	for name, value := range map[string]time.Duration{
		"SHARE_GRACE_PERIOD":     c.ShareGracePeriod,
		"ABANDONED_UPLOAD_AFTER": c.AbandonedUploadAfter,
		"SWEEP_INTERVAL":         c.SweepInterval,
	} {
		if value <= 0 {
			errs = append(errs, fmt.Errorf("%s must be above zero", name))
		}
	}
	return errors.Join(errs...)
}

// Web permits pages of the public origin, because a proxy that changes the Host
// header hides that such a page and the API have the same origin.
func (c Config) Web() web.Config {
	origins := slices.Clone(c.WebOrigins)
	if public := c.PublicBaseURL.origin(); public != "" {
		origins = append(origins, public)
	}
	return web.Config{Address: ":" + c.Port, Origins: origins}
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
	return strings.ToLower(parsed.Host)
}

// origin has the form that a browser sends. It is empty for a host that is not in
// that form, because an origin that no browser sends stops the startup.
func (u BaseURL) origin() string {
	scheme, _, _ := strings.Cut(strings.ToLower(string(u)), "://")
	defaultPort, known := map[string]string{"http": ":80", "https": ":443"}[scheme]
	host := strings.TrimSuffix(u.Host(), defaultPort)
	notASCII := func(r rune) bool { return r > unicode.MaxASCII }
	if !known || host == "" || strings.ContainsFunc(host, notASCII) {
		return ""
	}
	return scheme + "://" + host
}
