package config

import (
	"slices"
	"testing"
)

func TestThePublicAddressIsAnOrigin(t *testing.T) {
	for address, want := range map[string][]string{
		"https://drop.example.com":          {"https://drop.example.com"},
		"HTTPS://Drop.Example.com:443/base": {"https://Drop.Example.com:443"},
		"http://nas:3000/":                  {"http://nas:3000"},
		"https://bücher.example":            nil,
		"drop.example.com":                  nil,
		"":                                  nil,
	} {
		var c Config
		if err := c.PublicBaseURL.UnmarshalText([]byte(address)); err != nil {
			t.Fatal(err)
		}
		if got := c.PublicWeb().Origins; !slices.Equal(got, want) {
			t.Errorf("%q permits %q, want %q", address, got, want)
		}
	}
}
