package controllers

import (
	"net/http"
	"strings"
	"time"

	"github.com/bwees/gusset/web"
)

const (
	sessionCookieName      = "session"
	unlockCookieNamePrefix = "dropla_s_"

	unlockLifetime = 24 * time.Hour
	expired        = -1
)

// Origin is the address that the browser of the visitor shows.
//
// It uses the forwarded headers of each proxy, and not only of a trusted one: most
// instances have no list of their proxies, and a client that sends a wrong value
// changes only its own response.
type Origin struct {
	Host   string
	Secure bool
}

// originOf prefers the forwarded host, because a proxy can change the direct one.
func originOf(r *http.Request) Origin {
	origin := Origin{
		Host:   r.Host,
		Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	}
	if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		origin.Host = strings.TrimSpace(first)
	}
	return origin
}

// Cookies are for a cookie whose name is not constant.
type Cookies []*http.Cookie

func (c Cookies) Value(name string) string {
	for _, cookie := range c {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	return ""
}

func (o Origin) String() string {
	if o.Secure {
		return "https://" + o.Host
	}
	return "http://" + o.Host
}

func (o Origin) cookie(name, value string, lifetime time.Duration) *http.Cookie {
	cookie := web.NewCookie(name, value, lifetime)
	cookie.Secure = o.Secure
	return cookie
}

func (o Origin) sessionCookie(token string, lifetime time.Duration) *http.Cookie {
	return o.cookie(sessionCookieName, token, lifetime)
}

// shareUnlockCookie remembers that a visitor entered a Share's password.
//
// It is keyed on the Share's internal id rather than its link token, so the
// cookie name never embeds the link secret and the grant survives link rotation
// — rotation revokes URLs, a password change revokes unlocks, and the two are
// deliberately independent levers. Path=/ is required because Share metadata
// lives under /api/s/ while downloads live under /s/.
func (o Origin) shareUnlockCookie(shareID, unlockToken string) *http.Cookie {
	return o.cookie(unlockCookieNamePrefix+shareID, unlockToken, unlockLifetime)
}

func (c Cookies) unlockToken(shareID string) string { return c.Value(unlockCookieNamePrefix + shareID) }
