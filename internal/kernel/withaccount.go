package kernel

import (
	"bytes"
	"encoding/json"
	"sync"

	"github.com/invopop/jsonschema"
)

// WithAccount is the arguments of a tool plus `account`, in one flat JSON
// object: {"account": "business", "chat": "...", ...}.
type WithAccount[T any] struct {
	Account string
	Args    T
}

func (w *WithAccount[T]) UnmarshalJSON(data []byte) error {
	var head struct {
		Account string `json:"account"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	w.Account = head.Account
	if len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "null" {
		return nil
	}
	return json.Unmarshal(data, &w.Args)
}

var accountHint struct {
	mu   sync.Mutex
	text string
}

// SetAccountHint sets the description of the `account` argument that
// WithAccount adds to every tool schema.
func SetAccountHint(text string) {
	accountHint.mu.Lock()
	accountHint.text = text
	accountHint.mu.Unlock()
}

// schemaReflector matches the settings mcp-golang uses for tool schemas.
var schemaReflector = jsonschema.Reflector{
	Anonymous:                  true,
	AllowAdditionalProperties:  true,
	RequiredFromJSONSchemaTags: true,
	DoNotReference:             true,
	ExpandedStruct:             true,
}

// JSONSchema is the schema of T with an `account` property added.
func (WithAccount[T]) JSONSchema() *jsonschema.Schema {
	var zero T
	s := schemaReflector.Reflect(&zero)
	accountHint.mu.Lock()
	desc := accountHint.text
	accountHint.mu.Unlock()
	if s.Properties == nil {
		s.Properties = jsonschema.NewProperties()
	}
	s.Properties.Set("account", &jsonschema.Schema{Type: "string", Description: desc})
	s.Properties.MoveToFront("account")
	return s
}
