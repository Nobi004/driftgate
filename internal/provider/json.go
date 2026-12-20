package provider

import (
	"bytes"
	"encoding/json"
)

// decodeJSONValue decodes a JSON document into a generic value.
//
// Numbers are decoded as json.Number so that a value read from a provider
// response keeps the literal form it was sent with. Re-encoding it through
// canonicalJSON then produces byte-identical output for byte-identical input,
// which is what a stable baseline comparison needs.
func decodeJSONValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}
