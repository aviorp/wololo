package llm

import "context"

// Client sends one image plus text and returns the model's JSON text.
type Client interface {
	Generate(ctx context.Context, req Request) (string, error)
}

type Request struct {
	System    string
	Prompt    string
	Image     []byte
	ImageMIME string
	Schema    *Schema
}

type SchemaType string

const (
	TYPE_OBJECT  SchemaType = "OBJECT"
	TYPE_STRING  SchemaType = "STRING"
	TYPE_INTEGER SchemaType = "INTEGER"
	TYPE_ARRAY   SchemaType = "ARRAY"
)

// Schema is a small provider-neutral response schema.
type Schema struct {
	Type       SchemaType
	Properties map[string]*Schema
	Items      *Schema
	Enum       []string
	Required   []string
	Nullable   bool
}
