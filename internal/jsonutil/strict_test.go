package jsonutil

import "testing"

func TestValidate(t *testing.T) {
	for _, data := range []string{`{"a":[1,true,null]}`, `[]`, `"text"`, `0`} {
		if err := Validate([]byte(data)); err != nil {
			t.Errorf("valid %s: %v", data, err)
		}
	}
	for _, data := range []string{`{"a":1,"a":2}`, `{"nested":{"a":1,"a":2}}`, `{} {}`, `{} garbage`, `{"a":`, `]`, ``} {
		if err := Validate([]byte(data)); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}
