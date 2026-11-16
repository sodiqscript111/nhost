package embeddings

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/gqlgo/gqlgenc/clientv2"
	"github.com/nhost/nhost/services/ai/hasura"
)

const (
	testQuery    = "query GetOutdated { movies { id name } }"
	testMutation = "mutation Update($id: uuid!, $embeddings: vector) { id }"
)

type fakeHasura struct {
	rows        []map[string]any
	queries     int
	mutatedRows []any
}

func (f *fakeHasura) GetAiAutoEmbeddingsConfigurations(
	context.Context,
	*hasura.AiAutoEmbeddingsConfigurationBoolExp,
	...clientv2.RequestInterceptor,
) (*hasura.GetAiAutoEmbeddingsConfigurations, error) {
	return &hasura.GetAiAutoEmbeddingsConfigurations{AiAutoEmbeddingsConfigurations: nil}, nil
}

func (f *fakeHasura) RawQuery(_ context.Context, query string, vars map[string]any, res any) error {
	switch query {
	case testQuery:
		f.queries++

		b, err := json.Marshal(map[string]any{"data": map[string]any{"movies": f.rows}})
		if err != nil {
			return fmt.Errorf("marshal rows: %w", err)
		}

		if err := json.Unmarshal(b, res); err != nil {
			return fmt.Errorf("unmarshal rows: %w", err)
		}
	case testMutation:
		f.mutatedRows = append(f.mutatedRows, vars["id"])
	}

	return nil
}

type fakeEmbeddings struct{}

func (fakeEmbeddings) EmbeddingsGenerate(context.Context, string, string) ([]float64, error) {
	return []float64{0.1, 0.2}, nil
}

func TestRunFetchesPendingRowsOnce(t *testing.T) {
	t.Parallel()

	h := &fakeHasura{
		rows: []map[string]any{
			{"id": "1", "name": "a"},
			{"id": "2", "name": "b"},
			{"id": "3", "name": "c"},
		},
		queries:     0,
		mutatedRows: nil,
	}

	p := New(0, h, fakeEmbeddings{}, slog.New(slog.DiscardHandler))

	p.run(t.Context(), &hasura.AiAutoEmbeddingsConfigurationFragment{
		ID:         "config",
		Name:       "movies",
		SchemaName: "public",
		TableName:  "movies",
		ColumnName: "embeddings",
		Model:      "text-embedding-3-small",
		Query:      new(testQuery),
		Mutation:   new(testMutation),
		LastRun:    nil,
	}, slog.New(slog.DiscardHandler))

	if h.queries != 1 {
		t.Errorf("pending rows fetched %d times, want 1", h.queries)
	}

	if diff := cmp.Diff([]any{"1", "2", "3"}, h.mutatedRows); diff != "" {
		t.Errorf("updated rows mismatch (-want +got):\n%s", diff)
	}
}
