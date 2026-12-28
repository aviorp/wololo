package llm

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"google.golang.org/genai"
)

func TestToGenai(t *testing.T) {
	yes := true
	tests := []struct {
		name string
		in   *Schema
		want *genai.Schema
	}{
		{"nil", nil, nil},
		{"string enum", &Schema{Type: TYPE_STRING, Enum: []string{"a", "b"}}, &genai.Schema{Type: genai.TypeString, Enum: []string{"a", "b"}}},
		{"nullable integer", &Schema{Type: TYPE_INTEGER, Nullable: true}, &genai.Schema{Type: genai.TypeInteger, Nullable: &yes}},
		{"array items", &Schema{Type: TYPE_ARRAY, Items: &Schema{Type: TYPE_STRING}}, &genai.Schema{Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}}},
		{
			"object required",
			&Schema{Type: TYPE_OBJECT, Required: []string{"a"}, Properties: map[string]*Schema{"a": {Type: TYPE_STRING}}},
			&genai.Schema{Type: genai.TypeObject, Required: []string{"a"}, Properties: map[string]*genai.Schema{"a": {Type: genai.TypeString}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toGenai(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v want %+v", got, tt.want)
			}
		})
	}
}

func TestIsBadRequest(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"400", fmt.Errorf("wrapped: %w", genai.APIError{Code: 400}), true},
		{"429", genai.APIError{Code: 429}, false},
		{"other", errors.New("boom"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isBadRequest(tt.err); got != tt.want {
				t.Fatalf("isBadRequest = %v, want %v", got, tt.want)
			}
		})
	}
}
