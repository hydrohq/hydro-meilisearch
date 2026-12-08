// Package meilisearch implements an official zero-SDK Meilisearch indexing
// webhook receiver and public search proxy for HydroGo.
package meilisearch

import (
	"errors"
	"net/url"
	"strings"

	"github.com/hydrohq/hydrogo/internal/config"
)

// Config holds Meilisearch connection and webhook settings from `meilisearch:` in config.yaml.
type Config struct {
	HostURL       string `yaml:"host_url"`
	APIKey        string `yaml:"api_key"`
	IndexPrefix   string `yaml:"index_prefix"`
	WebhookSecret string `yaml:"webhook_secret"`
}

func (c Config) Enabled() bool {
	return strings.TrimSpace(c.HostURL) != ""
}

func (c Config) IndexName(collection string) string {
	col := strings.ToLower(strings.TrimSpace(collection))
	prefix := strings.ToLower(strings.TrimSpace(c.IndexPrefix))
	if prefix == "" {
		return col
	}
	return strings.TrimRight(prefix, "_-") + "_" + col
}

func init() {
	config.RegisterExtension(config.Extension{
		Section:  "meilisearch",
		Defaults: func() any { return &Config{} },
		Env:      applyEnv,
		Validate: validateExtension,
	})
}

func FromConfig(cfg config.Config) Config {
	if v, ok := config.ExtensionValue[*Config](cfg, "meilisearch"); ok && v != nil {
		return *v
	}
	return Config{}
}

func applyEnv(lookup config.LookupEnv, v any) error {
	c := v.(*Config)
	if val, ok := lookup("HYDRO_MEILISEARCH_URL"); ok && strings.TrimSpace(val) != "" {
		c.HostURL = strings.TrimRight(strings.TrimSpace(val), "/")
	}
	if val, ok := lookup("HYDRO_MEILISEARCH_API_KEY"); ok && strings.TrimSpace(val) != "" {
		c.APIKey = strings.TrimSpace(val)
	}
	if val, ok := lookup("HYDRO_MEILISEARCH_INDEX_PREFIX"); ok && strings.TrimSpace(val) != "" {
		c.IndexPrefix = strings.TrimSpace(val)
	}
	if val, ok := lookup("HYDRO_MEILISEARCH_WEBHOOK_SECRET"); ok && strings.TrimSpace(val) != "" {
		c.WebhookSecret = strings.TrimSpace(val)
	}
	return nil
}

func validateExtension(_ config.Config, v any) error {
	c := v.(*Config)
	if !c.Enabled() {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(c.HostURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("meilisearch.host_url must be a valid http(s) URL")
	}
	if strings.ContainsAny(c.APIKey+c.WebhookSecret, "\r\n\x00") {
		return errors.New("meilisearch credentials contain invalid characters")
	}
	return nil
}
