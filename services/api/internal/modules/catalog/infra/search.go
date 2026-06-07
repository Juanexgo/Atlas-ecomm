package infra

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/google/uuid"
)

// MeiliSearch is a thin Meilisearch adapter implementing domain.SearchIndex via
// the HTTP API (no SDK dependency). The "products" index uses id as primary key.
type MeiliSearch struct {
	host, key string
	http      *http.Client
}

func NewMeiliSearch(host, key string) *MeiliSearch {
	return &MeiliSearch{host: host, key: key, http: &http.Client{Timeout: 3 * time.Second}}
}

func (m *MeiliSearch) Index(ctx context.Context, docs []domain.SearchDoc) error {
	body, _ := json.Marshal(docs)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		m.host+"/indexes/products/documents", bytes.NewReader(body))
	if err != nil {
		return err
	}
	m.auth(req)
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (m *MeiliSearch) Search(ctx context.Context, text, category string, limit int) ([]uuid.UUID, error) {
	payload := map[string]any{"q": text, "limit": limit}
	if category != "" {
		payload["filter"] = "category = " + strconv(category)
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		m.host+"/indexes/products/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	m.auth(req)
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out struct {
		Hits []struct {
			ID string `json:"id"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(out.Hits))
	for _, h := range out.Hits {
		if id, err := uuid.Parse(h.ID); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (m *MeiliSearch) auth(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if m.key != "" {
		req.Header.Set("Authorization", "Bearer "+m.key)
	}
}

func strconv(s string) string { return `"` + url.QueryEscape(s) + `"` }

// NoopSearch satisfies domain.SearchIndex when search is disabled (e.g. tests, or
// envs without Meilisearch). List then falls back to a Postgres LIKE filter.
type NoopSearch struct{}

func (NoopSearch) Index(context.Context, []domain.SearchDoc) error { return nil }
func (NoopSearch) Search(context.Context, string, string, int) ([]uuid.UUID, error) {
	return nil, errContext
}

var errContext = &searchDisabled{}

type searchDisabled struct{}

func (*searchDisabled) Error() string { return "search disabled" }
