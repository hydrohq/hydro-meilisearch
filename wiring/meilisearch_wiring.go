//go:build hydromeilisearch

package main

import (
	"github.com/hydrohq/hydrogo/internal/auth"
	"github.com/hydrohq/hydrogo/internal/config"
	"github.com/hydrohq/hydrogo/internal/server"
	"github.com/hydrohq/hydrogo/modules/search/meilisearch"
)

func init() {
	server.AllowDuringMaintenance(meilisearch.SyncWebhookPath)

	registerAuthAddon(authAddon{
		Name: "meilisearch",
		Enabled: func(_ map[string]bool, cfg config.Config) bool {
			return meilisearch.FromConfig(cfg).Enabled()
		},
		CSRFExemptPaths: func(_ map[string]bool, cfg config.Config) []string {
			if !meilisearch.FromConfig(cfg).Enabled() {
				return nil
			}
			return []string{meilisearch.SyncWebhookPath}
		},
		Routes: func(a *serveApp) []auth.HTTPRoute {
			return meilisearch.Handler{
				Config: meilisearch.FromConfig(a.cfg),
				Logger: a.logger,
			}.Routes()
		},
	})
}
