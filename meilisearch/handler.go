package meilisearch

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/hydrohq/hydrogo/internal/auth"
)

const (
	SyncWebhookPath = "/api/v1/search/meilisearch/sync"
	SearchPath      = "/api/v1/search/meilisearch/{collection}"

	maxSyncBodyBytes = 1 << 20
)

var validCollectionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type Handler struct {
	Config Config
	Client *Client
	Logger *slog.Logger
}

func (h Handler) client() *Client {
	if h.Client != nil {
		return h.Client
	}
	return NewClient(h.Config)
}

func (h Handler) Routes() []auth.HTTPRoute {
	return []auth.HTTPRoute{
		{Pattern: "POST " + SyncWebhookPath, Public: true, Handler: http.HandlerFunc(h.syncWebhook)},
		{Pattern: "GET " + SearchPath, Public: true, Handler: http.HandlerFunc(h.search)},
	}
}

// VerifyWebhookSignature validates HMAC-SHA256 hex digest (optionally prefixed with "sha256=").
func VerifyWebhookSignature(payload []byte, header, secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil
	}
	sig := strings.TrimSpace(header)
	sig = strings.TrimPrefix(sig, "sha256=")
	if sig == "" {
		return errors.New("missing X-Hydro-Signature header")
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return errors.New("invalid X-Hydro-Signature hex")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	if !hmac.Equal(mac.Sum(nil), got) {
		return errors.New("webhook signature mismatch")
	}
	return nil
}

type syncPayload struct {
	Topic      string         `json:"topic"`
	Event      string         `json:"event"`
	Collection string         `json:"collection"`
	RecordID   string         `json:"record_id"`
	ID         string         `json:"id"`
	Record     map[string]any `json:"record"`
	Data       map[string]any `json:"data"`
}

func (h Handler) syncWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSyncBodyBytes+1))
	if err != nil || len(body) > maxSyncBodyBytes {
		http.Error(w, "invalid webhook payload", http.StatusBadRequest)
		return
	}
	if err := VerifyWebhookSignature(body, r.Header.Get("X-Hydro-Signature"), h.Config.WebhookSecret); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	var payload syncPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	col := strings.ToLower(strings.TrimSpace(payload.Collection))
	if col == "" {
		// Derive collection from topic like "content.articles.published"
		parts := strings.Split(strings.TrimSpace(payload.Topic), ".")
		if len(parts) >= 2 {
			col = strings.ToLower(parts[1])
		}
	}
	if !validCollectionPattern.MatchString(col) {
		http.Error(w, "invalid collection", http.StatusBadRequest)
		return
	}

	index := h.Config.IndexName(col)
	action := strings.ToLower(strings.TrimSpace(payload.Event + " " + payload.Topic))
	doc := payload.Record
	if doc == nil {
		doc = payload.Data
	}
	recordID := strings.TrimSpace(payload.RecordID)
	if recordID == "" {
		recordID = strings.TrimSpace(payload.ID)
	}
	if recordID == "" && doc != nil {
		if rawID, ok := doc["id"].(string); ok {
			recordID = strings.TrimSpace(rawID)
		}
	}

	if strings.Contains(action, "delete") || strings.Contains(action, "unpublish") || strings.Contains(action, "retract") {
		if recordID == "" {
			http.Error(w, "record_id is required for delete", http.StatusBadRequest)
			return
		}
		if err := h.client().DeleteDocument(r.Context(), index, recordID); err != nil {
			http.Error(w, "meilisearch delete failed", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	if doc == nil {
		http.Error(w, "record payload is required", http.StatusBadRequest)
		return
	}
	if recordID != "" {
		if _, exists := doc["id"]; !exists {
			doc["id"] = recordID
		}
	}
	if err := h.client().UpsertDocuments(r.Context(), index, []map[string]any{doc}); err != nil {
		http.Error(w, "meilisearch upsert failed", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h Handler) search(w http.ResponseWriter, r *http.Request) {
	col := strings.ToLower(strings.TrimSpace(r.PathValue("collection")))
	if !validCollectionPattern.MatchString(col) {
		http.Error(w, "invalid collection", http.StatusBadRequest)
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = parsed
	}
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 10000 {
			http.Error(w, "offset must be between 0 and 10000", http.StatusBadRequest)
			return
		}
		offset = parsed
	}

	res, err := h.client().Search(r.Context(), h.Config.IndexName(col), SearchParams{
		Query:  r.URL.Query().Get("q"),
		Limit:  limit,
		Offset: offset,
		Filter: r.URL.Query().Get("filter"),
	})
	if err != nil {
		http.Error(w, "search query failed", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res)
}
