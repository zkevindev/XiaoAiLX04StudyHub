package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListModelCatalogKeepsAllDiscoveredModels(t *testing.T) {
	models := make([]ModelInfo, 205)
	for i := range models {
		models[i].ID = fmt.Sprintf("model-%03d", i)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": models})
	}))
	defer upstream.Close()

	catalog, err := NewClient().ListModelCatalog(context.Background(), Options{BaseURL: upstream.URL, APIKey: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog) != len(models) || catalog[len(catalog)-1].ID != models[len(models)-1].ID {
		t.Fatalf("catalog contains %d of %d models", len(catalog), len(models))
	}
}

func TestListModelsOpenAICompatible(t *testing.T) {
	var gotAuth, gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"z-model","name":"Z Model","context_window":65536,"input_modalities":["text","image"]},{"id":"a-model"},{"id":"z-model"},{"id":""},{"id":42}]}`))
	}))
	defer upstream.Close()
	models, err := NewClient().ListModels(context.Background(), Options{BaseURL: upstream.URL + "/v1", APIKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer secret" || gotPath != "/v1/models" {
		t.Fatalf("unexpected request %q %q", gotAuth, gotPath)
	}
	if len(models) != 2 || models[0] != "a-model" || models[1] != "z-model" {
		t.Fatalf("unexpected models: %+v", models)
	}
	catalog, err := NewClient().ListModelCatalog(context.Background(), Options{BaseURL: upstream.URL + "/v1", APIKey: "secret"})
	if err != nil || len(catalog) != 2 || catalog[1].Name != "Z Model" || catalog[1].ContextWindow != 65536 || len(catalog[1].InputModalities) != 2 {
		t.Fatalf("model metadata was lost: %+v, %v", catalog, err)
	}
}

func TestListModelsRejectsRedirectAndUnsafeResponses(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("redirect must not be followed")
	}))
	defer final.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	if _, err := NewClient().ListModels(context.Background(), Options{BaseURL: redirect.URL + "/v1", APIKey: "secret"}); err == nil || !strings.Contains(err.Error(), "307") {
		t.Fatalf("redirect not rejected: %v", err)
	}
	unauthorized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"secret-upstream-detail"}`))
	}))
	defer unauthorized.Close()
	if _, err := NewClient().ListModels(context.Background(), Options{BaseURL: unauthorized.URL + "/v1", APIKey: "secret"}); err == nil || strings.Contains(err.Error(), "secret-upstream-detail") {
		t.Fatalf("unsafe upstream error: %v", err)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer empty.Close()
	if _, err := NewClient().ListModels(context.Background(), Options{BaseURL: empty.URL + "/v1", APIKey: "secret"}); err == nil {
		t.Fatal("empty model list accepted")
	}
}
