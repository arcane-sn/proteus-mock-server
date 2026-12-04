package core

import (
	"errors"
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older, newer := t0, t0.Add(time.Hour)

	base := Request{
		Method:  "POST",
		Path:    "/users/42",
		Query:   map[string][]string{"q": {"abc"}},
		Headers: map[string][]string{"X-Key": {"secret"}},
		Body:    []byte(`{"name":"bob"}`),
	}

	tests := []struct {
		name       string
		rules      []Rule
		req        Request
		wantStatus MatchStatus
		wantID     string
		wantParams map[string]string
		wantErr    error
	}{
		{
			name: "selects rule on method path query header",
			rules: []Rule{{
				ID: "a", Method: "POST", PathPattern: "/users/:id",
				QueryConditions:  []Condition{{Name: "q", Op: OpEquals, Value: "abc"}},
				HeaderConditions: []Condition{{Name: "x-key", Op: OpExists}},
			}},
			req: base, wantStatus: Matched, wantID: "a", wantParams: map[string]string{"id": "42"},
		},
		{
			name:  "multiple params",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id/posts/:pid"}},
			req: Request{Method: "POST", Path: "/users/1/posts/9"}, wantStatus: Matched, wantID: "a",
			wantParams: map[string]string{"id": "1", "pid": "9"},
		},
		{name: "wrong method", rules: []Rule{{ID: "a", Method: "GET", PathPattern: "/users/:id"}}, req: base, wantStatus: NoMatch},
		{name: "wrong path", rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/accounts/:id"}}, req: base, wantStatus: NoMatch},
		{
			name: "wrong query",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				QueryConditions: []Condition{{Name: "q", Op: OpEquals, Value: "zzz"}}}},
			req: base, wantStatus: NoMatch,
		},
		{
			name: "wrong header",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				HeaderConditions: []Condition{{Name: "X-Key", Op: OpEquals, Value: "nope"}}}},
			req: base, wantStatus: NoMatch,
		},
		{name: "empty rules", rules: nil, req: base, wantStatus: NoMatch},
		{
			name: "higher priority wins",
			rules: []Rule{
				{ID: "low", Method: "POST", PathPattern: "/users/42", Priority: 1, CreatedAt: older},
				{ID: "high", Method: "POST", PathPattern: "/users/:id", Priority: 5, CreatedAt: newer},
			},
			req: base, wantStatus: Matched, wantID: "high", wantParams: map[string]string{"id": "42"},
		},
		{
			name: "equal priority: more specific wins",
			rules: []Rule{
				{ID: "param", Method: "POST", PathPattern: "/users/:id", CreatedAt: older},
				{ID: "literal", Method: "POST", PathPattern: "/users/42", CreatedAt: newer},
			},
			req: base, wantStatus: Matched, wantID: "literal", wantParams: map[string]string{},
		},
		{
			name: "equal priority and specificity: older wins",
			rules: []Rule{
				{ID: "a", Method: "POST", PathPattern: "/users/:id", CreatedAt: newer},
				{ID: "b", Method: "POST", PathPattern: "/users/:x", CreatedAt: older},
			},
			req: base, wantStatus: Matched, wantID: "b", wantParams: map[string]string{"x": "42"},
		},
		{
			name: "all equal: ID asc",
			rules: []Rule{
				{ID: "b", Method: "POST", PathPattern: "/users/:id", CreatedAt: older},
				{ID: "a", Method: "POST", PathPattern: "/users/:id", CreatedAt: older},
			},
			req: base, wantStatus: Matched, wantID: "a", wantParams: map[string]string{"id": "42"},
		},
		{
			name: "body failure is ValidationFailed not NoMatch",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				BodyConditions: []BodyCondition{{Op: BodyOpContains, Value: "alice"}}}},
			req: base, wantStatus: ValidationFailed, wantID: "a", wantParams: map[string]string{"id": "42"},
		},
		{
			name: "body conditions do not affect selection",
			rules: []Rule{
				{ID: "strict", Method: "POST", PathPattern: "/users/:id", Priority: 9,
					BodyConditions: []BodyCondition{{Op: BodyOpRegex, Value: "^nope$"}}},
				{ID: "loose", Method: "POST", PathPattern: "/users/:id", Priority: 1},
			},
			req: base, wantStatus: ValidationFailed, wantID: "strict", wantParams: map[string]string{"id": "42"},
		},
		{
			name: "body passes",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				BodyConditions: []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.name", Value: "bob"}}}},
			req: base, wantStatus: Matched, wantID: "a", wantParams: map[string]string{"id": "42"},
		},
		{
			name: "invalid regex in header condition",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				HeaderConditions: []Condition{{Name: "X-Key", Op: OpRegex, Value: "("}}}},
			req: base, wantErr: ErrInvalidRegex,
		},
		{
			name: "invalid regex in body condition",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				BodyConditions: []BodyCondition{{Op: BodyOpRegex, Value: "("}}}},
			req: base, wantErr: ErrInvalidRegex,
		},
		{
			name: "invalid JSON body",
			rules: []Rule{{ID: "a", Method: "POST", PathPattern: "/users/:id",
				BodyConditions: []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.name", Value: "bob"}}}},
			req:     Request{Method: "POST", Path: "/users/42", Body: []byte("not json")},
			wantErr: ErrInvalidJSONBody,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Match(tt.rules, tt.req)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Status != tt.wantStatus {
				t.Fatalf("status = %v, want %v", got.Status, tt.wantStatus)
			}
			if tt.wantStatus == NoMatch {
				if got.Rule != nil {
					t.Fatalf("rule = %v, want nil", got.Rule)
				}
				return
			}
			if got.Rule == nil || got.Rule.ID != tt.wantID {
				t.Fatalf("rule = %+v, want ID %q", got.Rule, tt.wantID)
			}
			if len(got.PathParams) != len(tt.wantParams) {
				t.Fatalf("params = %v, want %v", got.PathParams, tt.wantParams)
			}
			for k, v := range tt.wantParams {
				if got.PathParams[k] != v {
					t.Fatalf("params = %v, want %v", got.PathParams, tt.wantParams)
				}
			}
			if (tt.wantStatus == ValidationFailed) != (got.Failure != nil) {
				t.Fatalf("failure = %v for status %v", got.Failure, got.Status)
			}
		})
	}
}

func TestMatchDeterministicAcrossOrder(t *testing.T) {
	t0 := time.Now()
	rules := []Rule{
		{ID: "c", Method: "GET", PathPattern: "/x/:a", CreatedAt: t0},
		{ID: "a", Method: "GET", PathPattern: "/x/:b", CreatedAt: t0},
		{ID: "b", Method: "GET", PathPattern: "/x/:c", CreatedAt: t0},
	}
	req := Request{Method: "GET", Path: "/x/1"}
	for i := 0; i < 3; i++ {
		rules = append(rules[1:], rules[0])
		got, err := Match(rules, req)
		if err != nil || got.Rule.ID != "a" {
			t.Fatalf("got %+v, err %v; want rule a", got.Rule, err)
		}
	}
}
