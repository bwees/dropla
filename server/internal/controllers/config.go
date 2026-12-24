package controllers

import (
	"context"
	"strings"

	"app/internal/config"
	"app/internal/dtos"

	"github.com/bwees/gusset/web"
)

type ConfigController struct{ config config.Config }

func NewConfigController(c config.Config) *ConfigController { return &ConfigController{config: c} }

func (c *ConfigController) RegisterRoutes(r *web.Router) {
	// An anonymous visitor holding an Upload Box link needs the request-body ceiling
	// before uploading, so this is reachable without a session.
	r.Get("/config", c.get, web.Route{Access: web.Public(), ID: "getInstanceConfig"})
}

func (c *ConfigController) get(_ context.Context, in struct{ Origin Origin }) (dtos.InstanceConfigDto, error) {
	return dtos.InstanceConfigDto{MaxRequestBytes: c.maxRequestBytes(in.Origin)}, nil
}

// maxRequestBytes reports the ceiling for the origin a request arrived through,
// which the client cannot determine for itself: the same instance is reachable
// both through a proxy that caps request bodies and directly, and only the
// server knows which name belongs to which.
//
// Any origin that is not the configured public one is reported as uncapped. That
// direction of error is the recoverable one — an oversized request is refused
// visibly, whereas guessing a cap would silently throttle every private
// transfer.
func (c *ConfigController) maxRequestBytes(origin Origin) int64 {
	public := c.config.PublicBaseURL.Host()
	if public == "" || !strings.EqualFold(origin.Host, public) {
		return 0
	}
	return c.config.PublicMaxRequestBytes
}
