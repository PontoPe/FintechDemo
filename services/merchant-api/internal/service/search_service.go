package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/google/uuid"

	"github.com/pedro/fintech/services/merchant-api/internal/model"
)

const indexName = "transactions"

// esDocument is the shape of a document stored in Elasticsearch.
//
// Why is this different from model.Transaction?
// In a relational database we normalize data (customers in one table, orders in
// another) to avoid duplication. In Elasticsearch we denormalize — we flatten
// everything into a single document. There's no JOIN in ES. If you want to search
// by customer_name, that field must live directly on the document. The tradeoff:
// if a customer changes their name, every document has stale data. For a search
// index this is usually acceptable — the source of truth is still Postgres.
type esDocument struct {
	ID              string `json:"id"`
	MerchantID      string `json:"merchant_id"`
	CustomerName    string `json:"customer_name"`
	CustomerEmail   string `json:"customer_email"`
	TotalCents      int    `json:"total_cents"`
	Status          string `json:"status"`
	NumInstallments int    `json:"num_installments"`
	CreatedAt       string `json:"created_at"` // ISO 8601, required by ES "date" field type
}

type SearchService struct {
	es *elasticsearch.Client
}

func NewSearchService(es *elasticsearch.Client) *SearchService {
	return &SearchService{es: es}
}

// EnsureIndex creates the Elasticsearch index with its field mapping if it doesn't exist.
//
// The mapping is the schema for your ES index. It tells ES:
//   - What fields exist
//   - The type of each field (text, keyword, integer, date)
//   - How to analyze/index each field
//
// "text" vs "keyword" is the most important distinction:
//   - "text": ES tokenizes the value (splits on whitespace, lowercases, etc.) and
//     builds an inverted index over the tokens. Searching for "alice" finds "Alice Johnson".
//     Good for full-text search. Cannot sort or aggregate on text fields.
//   - "keyword": stored as-is, no tokenization. Good for exact matches, filtering,
//     sorting, and aggregations. "Alice Johnson" only matches "Alice Johnson", not "alice".
//
// customer_name is "text" → full-text search.
// merchant_id and status are "keyword" → exact filter (we never search "merc" to find a merchant).
func (s *SearchService) EnsureIndex(ctx context.Context) error {
	res, err := s.es.Indices.Exists([]string{indexName},
		s.es.Indices.Exists.WithContext(ctx),
	)
	if err != nil {
		return fmt.Errorf("check index exists: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode == 200 {
		return nil // index already exists, nothing to do
	}

	mapping := `{
		"mappings": {
			"properties": {
				"id":               { "type": "keyword" },
				"merchant_id":      { "type": "keyword" },
				"customer_name":    { "type": "text", "analyzer": "standard" },
				"customer_email":   { "type": "keyword" },
				"total_cents":      { "type": "integer" },
				"status":           { "type": "keyword" },
				"num_installments": { "type": "integer" },
				"created_at":       { "type": "date" }
			}
		}
	}`

	createRes, err := s.es.Indices.Create(
		indexName,
		s.es.Indices.Create.WithContext(ctx),
		s.es.Indices.Create.WithBody(strings.NewReader(mapping)),
	)
	if err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	defer createRes.Body.Close()

	if createRes.IsError() {
		return fmt.Errorf("create index response error: %s", createRes.String())
	}

	return nil
}

// IndexTransaction upserts a single transaction document into Elasticsearch.
//
// We use the order UUID as the document ID. This means calling IndexTransaction
// twice with the same order is safe — the second call updates the first (upsert).
// This is important for the startup sync: we can run it every time without
// worrying about duplicate documents.
func (s *SearchService) IndexTransaction(ctx context.Context, t model.Transaction) error {
	doc := esDocument{
		ID:              t.ID.String(),
		MerchantID:      t.MerchantID.String(),
		CustomerName:    t.CustomerName,
		CustomerEmail:   t.CustomerEmail,
		TotalCents:      t.TotalCents,
		Status:          t.Status,
		NumInstallments: t.NumInstallments,
		CreatedAt:       t.CreatedAt.UTC().Format(time.RFC3339),
	}

	body, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("marshal document: %w", err)
	}

	res, err := s.es.Index(
		indexName,
		bytes.NewReader(body),
		s.es.Index.WithDocumentID(t.ID.String()),
		s.es.Index.WithContext(ctx),
	)
	if err != nil {
		return fmt.Errorf("index document: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		return fmt.Errorf("index response error: %s", res.String())
	}

	return nil
}

// Search queries Elasticsearch for transactions matching a query string,
// filtered to a specific merchant.
//
// The Elasticsearch Query DSL is a JSON language for describing searches.
// This uses a "bool" query, which is the standard way to combine conditions:
//
//	"bool": {
//	  "must":   [ ... ]   // all of these must match (AND) — affects relevance score
//	  "filter": [ ... ]   // all of these must match (AND) — does NOT affect score (faster)
//	  "should": [ ... ]   // at least one should match (OR)
//	  "must_not": [ ... ] // none of these should match (NOT)
//	}
//
// We use "filter" for merchant_id because it's an exact match we always need —
// there's no relevance score to compute. ES can cache filter results across queries.
//
// We use "must" with "match" for customer_name because it's full-text — ES needs
// to score results by relevance (how well does "alice" match "Alice Johnson"?).
//
// "fuzziness: AUTO" handles typos: "Alce" still finds "Alice" because they're
// within edit distance 1. AUTO means ES picks the right edit distance based on
// the length of the query term.
func (s *SearchService) Search(ctx context.Context, merchantID uuid.UUID, query string, limit, offset int) ([]model.Transaction, error) {
	esQuery := map[string]any{
		"from": offset,
		"size": limit,
		"query": map[string]any{
			"bool": map[string]any{
				"must": map[string]any{
					"match": map[string]any{
						"customer_name": map[string]any{
							"query":     query,
							"fuzziness": "AUTO",
						},
					},
				},
				"filter": map[string]any{
					"term": map[string]any{
						"merchant_id": merchantID.String(),
					},
				},
			},
		},
		"sort": []map[string]any{
			{"created_at": "desc"},
		},
	}

	body, err := json.Marshal(esQuery)
	if err != nil {
		return nil, fmt.Errorf("marshal query: %w", err)
	}

	res, err := s.es.Search(
		s.es.Search.WithContext(ctx),
		s.es.Search.WithIndex(indexName),
		s.es.Search.WithBody(bytes.NewReader(body)),
	)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		return nil, fmt.Errorf("search response error: %s", res.String())
	}

	// The ES response is a nested JSON structure. The documents we care about live at:
	// response.hits.hits[].{_source: our_document}
	//
	// _source is the original document we indexed. _score, _id, _index are ES metadata.
	var result struct {
		Hits struct {
			Hits []struct {
				Source esDocument `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}

	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}

	var transactions []model.Transaction
	for _, hit := range result.Hits.Hits {
		id, _ := uuid.Parse(hit.Source.ID)
		mID, _ := uuid.Parse(hit.Source.MerchantID)
		createdAt, _ := time.Parse(time.RFC3339, hit.Source.CreatedAt)

		transactions = append(transactions, model.Transaction{
			ID:              id,
			MerchantID:      mID,
			CustomerName:    hit.Source.CustomerName,
			CustomerEmail:   hit.Source.CustomerEmail,
			TotalCents:      hit.Source.TotalCents,
			Status:          hit.Source.Status,
			NumInstallments: hit.Source.NumInstallments,
			CreatedAt:       createdAt,
		})
	}

	return transactions, nil
}
