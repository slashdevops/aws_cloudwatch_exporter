package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMergeMetricsFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	got := MergeMetricsFiles([]string{
		write("m1.yaml", "MetricDataQueries:\n  - Id: m1\n  - Id: m2\n"),
		write("m2.yml", "MetricDataQueries:\n  - Id: m3\n"),
		write("m3.json", `{"MetricDataQueries": [{"Id": "m4"}]}`),
	})

	queries, ok := got["MetricDataQueries"].([]interface{})
	if !ok {
		t.Fatalf("MetricDataQueries: got %T, want a list", got["MetricDataQueries"])
	}

	want := []string{"m1", "m2", "m3", "m4"}
	if len(queries) != len(want) {
		t.Fatalf("got %d queries, want %d: %v", len(queries), len(want), queries)
	}
	for i, id := range want {
		if q := queries[i].(map[string]interface{}); q["Id"] != id {
			t.Errorf("query %d: got Id %v, want %s", i, q["Id"], id)
		}
	}
}
