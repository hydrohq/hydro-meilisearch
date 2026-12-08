package meilisearch

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func signHydro(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestMeilisearchSyncAndSearchProxy(t *testing.T) {
	var upserted bool
	var deleted bool
	var lastIndex string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ms_key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/indexes/prod_articles/documents":
			upserted = true
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":1}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/indexes/prod_articles/documents/art_1":
			deleted = true
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":2}`))
		case r.Method == http.MethodPost && r.URL.Path == "/indexes/prod_articles/search":
			lastIndex = "prod_articles"
			var sp SearchParams
			_ = json.NewDecoder(r.Body).Decode(&sp)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"hits":  []map[string]any{{"id": "art_1", "title": "Go CMS"}},
				"query": sp.Query,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := Config{
		HostURL:       srv.URL,
		APIKey:        "ms_key",
		IndexPrefix:   "prod",
		WebhookSecret: "whsec_ms",
	}
	h := Handler{Config: cfg}

	// Reject bad signature
	badReq := httptest.NewRequest(http.MethodPost, SyncWebhookPath, bytes.NewBufferString(`{"collection":"articles","record":{"id":"art_1"}}`))
	badReq.Header.Set("X-Hydro-Signature", "sha256=deadbeef")
	badRec := httptest.NewRecorder()
	h.syncWebhook(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad signature, got %d", badRec.Code)
	}

	// Upsert event
	upsertPayload := []byte(`{"topic":"content.articles.published","record":{"id":"art_1","title":"Go CMS"}}`)
	upReq := httptest.NewRequest(http.MethodPost, SyncWebhookPath, bytes.NewReader(upsertPayload))
	upReq.Header.Set("X-Hydro-Signature", signHydro(upsertPayload, cfg.WebhookSecret))
	upRec := httptest.NewRecorder()
	h.syncWebhook(upRec, upReq)
	if upRec.Code != http.StatusOK || !upserted {
		t.Fatalf("upsert status=%d upserted=%v", upRec.Code, upserted)
	}

	// Delete event
	delPayload := []byte(`{"topic":"content.articles.deleted","record_id":"art_1"}`)
	delReq := httptest.NewRequest(http.MethodPost, SyncWebhookPath, bytes.NewReader(delPayload))
	delReq.Header.Set("X-Hydro-Signature", signHydro(delPayload, cfg.WebhookSecret))
	delRec := httptest.NewRecorder()
	h.syncWebhook(delRec, delReq)
	if delRec.Code != http.StatusOK || !deleted {
		t.Fatalf("delete status=%d deleted=%v", delRec.Code, deleted)
	}

	// Search proxy
	searchReq := httptest.NewRequest(http.MethodGet, "/api/v1/search/meilisearch/articles?q=Go&limit=10", nil)
	searchReq.SetPathValue("collection", "articles")
	searchRec := httptest.NewRecorder()
	h.search(searchRec, searchReq)
	if searchRec.Code != http.StatusOK || lastIndex != "prod_articles" || !strings.Contains(searchRec.Body.String(), "Go CMS") {
		t.Fatalf("search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}
}
