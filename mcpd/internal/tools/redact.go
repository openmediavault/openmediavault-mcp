package tools

import (
	"bytes"
	"encoding/json"
)

// secretKeys are datamodel fields that hold secrets. Tool results are sent to
// a third-party LLM provider, so these values never leave the NAS.
var secretKeys = map[string]bool{"password": true, "privatekey": true, "secret": true, "wpapsk": true}

// Redact marshals v to JSON with all secret values replaced.
func Redact(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err = dec.Decode(&generic); err != nil {
		return nil, err
	}
	return json.Marshal(redact(generic))
}

func redact(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); ok && secretKeys[k] && s != "" {
				x[k] = "***"
			} else {
				x[k] = redact(e)
			}
		}
	case []any:
		for i, e := range x {
			x[i] = redact(e)
		}
	}
	return v
}
