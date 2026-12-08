# HydroGo Meilisearch Module (`hydro-meilisearch`)

Official open-source **Meilisearch** sync & search proxy overlay for [HydroGo](https://github.com/hydrohq/hydrogo) — zero third-party SDK dependencies, HMAC-SHA256 outbox webhook receiver, and instant search proxy.

## Quick Start

```bash
git clone https://github.com/hydrohq/hydrogo.git
git clone https://github.com/hydrohq/hydro-meilisearch.git

bash hydro-meilisearch/apply.sh ./hydrogo --build
```

```yaml
meilisearch:
  host_url: "http://127.0.0.1:7700"
  api_key: ""         # Prefer HYDRO_MEILISEARCH_API_KEY
  index_prefix: "app"
  webhook_secret: ""  # Prefer HYDRO_MEILISEARCH_WEBHOOK_SECRET

webhooks:
  - id: "meilisearch-sync"
    url: "http://127.0.0.1:8080/api/v1/search/meilisearch/sync"
    secret: "${HYDRO_MEILISEARCH_WEBHOOK_SECRET}"
    topics: ["content.*"]
```

### Endpoints

- `POST /api/v1/search/meilisearch/sync` *(HMAC-SHA256 `X-Hydro-Signature` verified)* — upserts published/updated records and deletes unpublished/deleted records in Meilisearch.
- `GET /api/v1/search/meilisearch/{collection}?q=...&limit=20&offset=0` *(public)* — proxies search queries directly to Meilisearch.

## License

MIT License — see [LICENSE](./LICENSE).
