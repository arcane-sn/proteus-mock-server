package core

import (
	"errors"
	"testing"
)

func TestEvalCondition(t *testing.T) {
	tests := []struct {
		name    string
		cond    Condition
		values  []string
		present bool
		want    bool
		wantErr bool
	}{
		{"equals pass", Condition{"k", OpEquals, "a"}, []string{"a"}, true, true, false},
		{"equals fail", Condition{"k", OpEquals, "a"}, []string{"b"}, true, false, false},
		{"equals any of multiple", Condition{"k", OpEquals, "b"}, []string{"a", "b"}, true, true, false},
		{"equals missing", Condition{"k", OpEquals, "a"}, nil, false, false, false},
		{"contains pass", Condition{"k", OpContains, "ell"}, []string{"hello"}, true, true, false},
		{"contains fail", Condition{"k", OpContains, "xyz"}, []string{"hello"}, true, false, false},
		{"contains any of multiple", Condition{"k", OpContains, "ell"}, []string{"a", "hello"}, true, true, false},
		{"exists pass", Condition{"k", OpExists, ""}, []string{"a"}, true, true, false},
		{"exists pass empty value", Condition{"k", OpExists, ""}, []string{""}, true, true, false},
		{"exists fail", Condition{"k", OpExists, ""}, nil, false, false, false},
		{"regex pass", Condition{"k", OpRegex, `^\d+$`}, []string{"123"}, true, true, false},
		{"regex fail", Condition{"k", OpRegex, `^\d+$`}, []string{"abc"}, true, false, false},
		{"regex any of multiple", Condition{"k", OpRegex, `^\d+$`}, []string{"abc", "42"}, true, true, false},
		{"regex missing", Condition{"k", OpRegex, `.*`}, nil, false, false, false},
		{"regex invalid", Condition{"k", OpRegex, `(`}, []string{"a"}, true, false, true},
		{"regex invalid with missing key", Condition{"k", OpRegex, `(`}, nil, false, false, true},
		{"unknown op", Condition{"k", Op("nope"), "a"}, []string{"a"}, true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := evalCondition(tt.cond, tt.values, tt.present)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.cond.Op == OpRegex && tt.wantErr && !errors.Is(err, ErrInvalidRegex) {
				t.Errorf("err = %v, want ErrInvalidRegex", err)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvalQueryConditions(t *testing.T) {
	query := map[string][]string{"page": {"2"}, "Tag": {"a", "b"}}
	tests := []struct {
		name    string
		conds   []Condition
		want    bool
		wantErr bool
	}{
		{"no conditions", nil, true, false},
		{"all pass", []Condition{{"page", OpEquals, "2"}, {"Tag", OpEquals, "b"}}, true, false},
		{"one fails", []Condition{{"page", OpEquals, "2"}, {"Tag", OpEquals, "z"}}, false, false},
		{"key is case sensitive", []Condition{{"tag", OpExists, ""}}, false, false},
		{"invalid regex errors", []Condition{{"page", OpRegex, "("}}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := evalQueryConditions(tt.conds, query)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvalHeaderConditions(t *testing.T) {
	req := Request{Headers: map[string][]string{"Content-Type": {"application/json"}, "X-Id": {"1", "2"}}}
	tests := []struct {
		name    string
		conds   []Condition
		want    bool
		wantErr bool
	}{
		{"no conditions", nil, true, false},
		{"name case-insensitive", []Condition{{"content-type", OpEquals, "application/json"}}, true, false},
		{"exists case-insensitive", []Condition{{"X-ID", OpExists, ""}}, true, false},
		{"multiple values any", []Condition{{"x-id", OpEquals, "2"}}, true, false},
		{"one fails", []Condition{{"x-id", OpEquals, "2"}, {"content-type", OpContains, "xml"}}, false, false},
		{"missing header", []Condition{{"x-missing", OpExists, ""}}, false, false},
		{"invalid regex errors", []Condition{{"x-id", OpRegex, "["}}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := evalHeaderConditions(tt.conds, req)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
