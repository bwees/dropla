package controllers

import (
	"net/http"
	"strings"
)

const (
	sessionCookieName      = "session"
	unlockCookieNamePrefix = "dropla_s_"
)

// Origin is the address that the browser of the visitor shows.
//
// It uses the forwarded headers of each proxy, and not only of a trusted one: an
// instance has no setting for its proxies, and a client that sends a wrong value
// changes only its own response.
type Origin struct {
	Host   string
	Secure bool
}

// originOf prefers the forwarded host because the tus handler is configured to
// respect forwarded headers, and the two must agree on which origin a request
// arrived through or uploads would be split on one path and not the other.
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

func (o Origin) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   o.Secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

func (o Origin) sessionCookie(token string, maxAge int) *http.Cookie {
	return o.cookie(sessionCookieName, token, maxAge)
}

// shareUnlockCookie remembers that a visitor entered a Share's password.
//
// It is keyed on the Share's internal id rather than its link token, so the
// cookie name never embeds the link secret and the grant survives link rotation
// — rotation revokes URLs, a password change revokes unlocks, and the two are
// deliberately independent levers. Path=/ is required because Share metadata
// lives under /api/s/ while downloads live under /s/.
func (o Origin) shareUnlockCookie(shareID, unlockToken string, maxAge int) *http.Cookie {
	return o.cookie(unlockCookieNamePrefix+shareID, unlockToken, maxAge)
}

func (c Cookies) unlockToken(shareID string) string { return c.Value(unlockCookieNamePrefix + shareID) }
