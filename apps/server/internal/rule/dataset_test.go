package rule

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
)

func TestDatasetRoundTripAndDefaults(t *testing.T) {
	ctx := context.Background()
	_, repo, u, p := setup(t)
	r := &Rule{ProjectID: p.ID, Method: "GET", Path: "/orders", ResponseStatus: 200, Enabled: true,
		ResponseMode: ModeDataset, Dataset: json.RawMessage(`[{"id":1},{"id":2}]`),
		DatasetConfig: DatasetConfig{MaxSize: 50, SearchFields: []string{"name"}}}
	if err := validate(r); err != nil {
		t.Fatal(err)
	}
	if r.DatasetSize != 2 || r.DatasetConfig.PageParam != "page" || r.DatasetConfig.DefaultSize != 10 ||
		r.DatasetConfig.Envelope != "default" || r.DatasetConfig.IDField != "id" || r.DatasetConfig.MaxSize != 50 {
		t.Fatalf("defaults not filled: %+v", r.DatasetConfig)
	}
	if err := repo.Create(ctx, u.ID, r); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Dataset) != `[{"id":1},{"id":2}]` || got.DatasetSize != 2 || got.ResponseMode != ModeDataset ||
		got.DatasetConfig.MaxSize != 50 || len(got.DatasetConfig.SearchFields) != 1 {
		t.Errorf("round trip: %s size=%d cfg=%+v", got.Dataset, got.DatasetSize, got.DatasetConfig)
	}
}

func TestDatasetHandlerValidationAndViews(t *testing.T) {
	_, repo, u, p := setup(t)
	h := NewRuleHandler(owner{}, repo).WithRuntime(NewRuntime())
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.ContextWithIdentity(r.Context(), auth.Identity{UserID: u.ID})))
		})
	})
	h.Mount(router)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	base := func(extra string) string {
		return `{"method":"GET","path":"/orders","response_status":200,"response_body":"","response_mode":"dataset"` + extra + `}`
	}
	var many strings.Builder
	many.WriteString("[")
	for i := 0; i <= MaxDatasetRows; i++ {
		if i > 0 {
			many.WriteString(",")
		}
		many.WriteString("{}")
	}
	many.WriteString("]")
	bad := map[string]string{
		"not an array":              `,"dataset":{"a":1}`,
		"array of scalars":          `,"dataset":[1,2]`,
		"array with null":           `,"dataset":[{"a":1},null]`,
		"too many rows":             `,"dataset":` + many.String(),
		"bad envelope":              `,"dataset":[],"dataset_config":{"envelope":"xml"}`,
		"default > max":             `,"dataset":[],"dataset_config":{"default_size":20,"max_size":10}`,
		"max too large":             `,"dataset":[],"dataset_config":{"max_size":5000}`,
		"same param twice":          `,"dataset":[],"dataset_config":{"page_param":"x","size_param":"x"}`,
		"bad param chars":           `,"dataset":[],"dataset_config":{"sort_param":"a b"}`,
		"empty search field":        `,"dataset":[],"dataset_config":{"search_fields":["a",""]}`,
		"repeated key":              `,"dataset":[],"dataset_config":{"data_key":"x","total_key":"x"}`,
		"pagination key = data key": `,"dataset":[],"dataset_config":{"pagination_key":"data"}`,
		"repeated nested key":       `,"dataset":[],"dataset_config":{"pagination_key":"p","total_key":"x","page_key":"x"}`,
		"has_next clashes":          `,"dataset":[],"dataset_config":{"has_next_key":"total"}`,
		"sort_by = sort param":      `,"dataset":[],"dataset_config":{"sort_by_param":"sort"}`,
		"alias on reserved page":    `,"dataset":[],"dataset_config":{"param_aliases":{"page":"x"}}`,
		"alias on reserved sort_by": `,"dataset":[],"dataset_config":{"param_aliases":{"sort_by":"x"}}`,
		"alias on custom reserved":  `,"dataset":[],"dataset_config":{"search_param":"find","param_aliases":{"find":"x"}}`,
		"alias empty target":        `,"dataset":[],"dataset_config":{"param_aliases":{"statuses":" "}}`,
		"alias bad key chars":       `,"dataset":[],"dataset_config":{"param_aliases":{"a b":"status"}}`,
		"contains_fields blank":     `,"dataset":[],"dataset_config":{"contains_fields":["a",""]}`,
	}
	for name, extra := range bad {
		if rec := call("POST", "/projects/"+p.ID+"/rules", base(extra)); rec.Code != 422 {
			t.Errorf("%s: status %d, want 422 (%.120s)", name, rec.Code, rec.Body.String())
		}
	}

	// A wrong JSON type is rejected while decoding (400), before validation.
	if rec := call("POST", "/projects/"+p.ID+"/rules", base(`,"dataset":[],"dataset_config":{"contains_fields":"a"}`)); rec.Code != 400 {
		t.Errorf("contains_fields as string: status %d, want 400", rec.Code)
	}

	rec := call("POST", "/projects/"+p.ID+"/rules", base(`,"dataset":[{"id":1,"name":"a"},{"id":2,"name":"b"}],"dataset_config":{"default_size":5,"pagination_key":"pagination","param_aliases":{"statuses":"status"},"contains_fields":["name"]}`))
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]json.RawMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if _, has := created["dataset"]; has || string(created["dataset_size"]) != "2" {
		t.Errorf("create response should carry dataset_size, not the rows: %s", rec.Body.String())
	}
	var id string
	_ = json.Unmarshal(created["id"], &id)

	list := call("GET", "/projects/"+p.ID+"/rules", "")
	if strings.Contains(list.Body.String(), `"dataset":`) || !strings.Contains(list.Body.String(), `"dataset_size":2`) {
		t.Errorf("list: %s", list.Body.String())
	}
	one := call("GET", "/projects/"+p.ID+"/rules/"+id, "")
	if !strings.Contains(one.Body.String(), `"dataset":[{"id":1,"name":"a"},{"id":2,"name":"b"}]`) ||
		!strings.Contains(one.Body.String(), `"default_size":5`) || !strings.Contains(one.Body.String(), `"pagination_key":"pagination"`) ||
		!strings.Contains(one.Body.String(), `"param_aliases":{"statuses":"status"}`) || !strings.Contains(one.Body.String(), `"sort_by_param":"sort_by"`) {
		t.Errorf("get: %s", one.Body.String())
	}
	// A toggle (PATCH) must not wipe the dataset.
	if rec := call("PATCH", "/projects/"+p.ID+"/rules/"+id, `{"enabled":false}`); rec.Code != 200 {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	if one := call("GET", "/projects/"+p.ID+"/rules/"+id, ""); !strings.Contains(one.Body.String(), `"dataset_size":2`) {
		t.Errorf("dataset lost after patch: %s", one.Body.String())
	}
}

// Configs saved before newer keys existed must read back with defaults.
func TestDatasetOldConfigGetsDefaultsOnLoad(t *testing.T) {
	ctx := context.Background()
	_, repo, u, p := setup(t)
	r := &Rule{ProjectID: p.ID, Method: "GET", Path: "/old", ResponseStatus: 200, Enabled: true, ResponseMode: ModeDataset,
		Dataset: json.RawMessage(`[]`)}
	if err := validate(r); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(ctx, u.ID, r); err != nil {
		t.Fatal(err)
	}
	old := `{"page_param":"page","size_param":"size","default_size":10,"max_size":100,"search_param":"q","sort_param":"sort","envelope":"default","data_key":"data","total_key":"total","page_key":"page","size_key":"size","total_pages_key":"total_pages","id_field":"id"}`
	if _, err := repo.db.ExecContext(ctx, "UPDATE rules SET dataset_config = ? WHERE id = ?", old, r.ID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.DatasetConfig; c.HasNextKey != "has_next" || c.HasPrevKey != "has_prev" || c.SortByParam != "sort_by" {
		t.Errorf("defaults missing on load: %+v", c)
	}
}
