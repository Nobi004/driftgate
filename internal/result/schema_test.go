package result

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSchemaFilesAreValidJSON(t *testing.T) {
	for _, name := range []string{"run.schema.json", "baseline.schema.json", "comparison.schema.json"} {
		path := filepath.Join("..", "..", "docs", "schemas", name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var parsed any
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("%s is not valid JSON: %v", name, err)
		}
	}
}
