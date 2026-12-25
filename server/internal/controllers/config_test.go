package controllers

import (
	"net/http"
	"testing"

	"app/internal/config"
)

func TestMaxRequestBytesCapsOnlyThePublicOrigin(t *testing.T) {
	const public = "https://dropla.example.io"

	cases := []struct {
		name          string
		base          config.BaseURL
		host          string
		forwardedHost string
		want          int64
	}{
		{"public host is capped", public, "dropla.example.io", "", 104857600},
		{"private host is uncapped", public, "dropla.example.lab", "", 0},
		{"host match ignores case", public, "DROPLA.EXAMPLE.IO", "", 104857600},
		{"forwarded host wins over the direct one", public, "dropla.svc.cluster.local", "dropla.example.io", 104857600},
		{"forwarded chain uses the original client hop", public, "dropla.svc.cluster.local", "dropla.example.io, proxy.internal", 104857600},
		{"forwarded private host stays uncapped", public, "dropla.example.io", "dropla.example.lab", 0},
		{"no public origin means no cap", "", "dropla.example.io", "", 0},
	}

	for _, c := range cases {
		r := &http.Request{Host: c.host, Header: http.Header{}}
		if c.forwardedHost != "" {
			r.Header.Set("X-Forwarded-Host", c.forwardedHost)
		}
		controller := NewConfigController(config.Config{PublicBaseURL: c.base, PublicMaxRequestBytes: 104857600})
		if got := controller.maxRequestBytes(originOf(r)); got != c.want {
			t.Errorf("%s: maxRequestBytes(host=%q forwarded=%q) = %d, want %d",
				c.name, c.host, c.forwardedHost, got, c.want)
		}
	}
}
