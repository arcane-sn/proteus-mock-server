package core

import (
	"errors"
	"testing"
)

func TestValidateBody(t *testing.T) {
	const doc = `{"a":{"b":[{"c":"x"},{"c":"y"}]},"n":42,"t":true,"z":null,"s":"hi"}`
	tests := []struct {
		name        string
		conds       []BodyCondition
		body        string
		wantOK      bool
		wantFailIdx int // -1 when no failure expected
		wantErr     error
		wantAnyErr  bool
	}{
		{"no conditions", nil, `anything`, true, -1, nil, false},
		{"contains pass", []BodyCondition{{Op: BodyOpContains, Value: "ell"}}, "hello", true, -1, nil, false},
		{"contains fail", []BodyCondition{{Op: BodyOpContains, Value: "xyz"}}, "hello", false, 0, nil, false},
		{"regex pass", []BodyCondition{{Op: BodyOpRegex, Value: `^\d+$`}}, "123", true, -1, nil, false},
		{"regex fail", []BodyCondition{{Op: BodyOpRegex, Value: `^\d+$`}}, "abc", false, 0, nil, false},
		{"regex invalid", []BodyCondition{{Op: BodyOpRegex, Value: `(`}}, "abc", false, -1, ErrInvalidRegex, true},
		{"json path nested pass", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a.b[1].c", Value: "y"}}, doc, true, -1, nil, false},
		{"json path nested fail", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a.b[0].c", Value: "y"}}, doc, false, 0, nil, false},
		{"json path number", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.n", Value: "42"}}, doc, true, -1, nil, false},
		{"json path bool", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.t", Value: "true"}}, doc, true, -1, nil, false},
		{"json path null", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.z", Value: "null"}}, doc, true, -1, nil, false},
		{"json path without dollar", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "s", Value: "hi"}}, doc, true, -1, nil, false},
		{"json path bracket key", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$['a']['b'][0]['c']", Value: "x"}}, doc, true, -1, nil, false},
		{"json path missing", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.nope", Value: "x"}}, doc, false, 0, nil, false},
		{"json path index out of range", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a.b[5]", Value: "x"}}, doc, false, 0, nil, false},
		{"json path malformed", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a.b[x]", Value: "x"}}, doc, false, -1, nil, true},
		{"invalid json", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a", Value: "x"}}, `{bad`, false, -1, ErrInvalidJSONBody, true},
		{"empty body json", []BodyCondition{{Op: BodyOpJSONPathEquals, Path: "$.a", Value: "x"}}, ``, false, -1, ErrInvalidJSONBody, true},
		{"non-json body ok for contains", []BodyCondition{{Op: BodyOpContains, Value: "bad"}}, `{bad`, true, -1, nil, false},
		{"AND all pass", []BodyCondition{
			{Op: BodyOpContains, Value: "hi"},
			{Op: BodyOpRegex, Value: `"n":\d+`},
			{Op: BodyOpJSONPathEquals, Path: "$.n", Value: "42"},
		}, doc, true, -1, nil, false},
		{"AND second fails", []BodyCondition{
			{Op: BodyOpContains, Value: "hi"},
			{Op: BodyOpJSONPathEquals, Path: "$.n", Value: "1"},
		}, doc, false, 1, nil, false},
		{"unknown op", []BodyCondition{{Op: BodyOp("nope")}}, "x", false, -1, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, failure, err := validateBody(tt.conds, []byte(tt.body))
			if (err != nil) != tt.wantAnyErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantAnyErr)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			if tt.wantFailIdx < 0 {
				if failure != nil {
					t.Errorf("unexpected failure %+v", failure)
				}
				return
			}
			if failure == nil {
				t.Fatal("want failure, got nil")
			}
			if failure.Index != tt.wantFailIdx || failure.Reason == "" {
				t.Errorf("failure = %+v, want index %d with reason", failure, tt.wantFailIdx)
			}
			if failure.Condition != tt.conds[tt.wantFailIdx] {
				t.Errorf("failure condition = %+v, want %+v", failure.Condition, tt.conds[tt.wantFailIdx])
			}
		})
	}
}
