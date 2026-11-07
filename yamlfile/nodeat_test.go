package yamlfile

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// nodeAt follows keys and indexes to the node a path names, and says
// whether it got there; where it did not, it gives the deepest node it
// reached, which is where an error points.
func TestNodeAtSaysWhetherItFoundThePath(t *testing.T) {
	var doc yaml.Node
	raw := "scene:\n  count: 1\n  stars:\n    - a\n    - b\n"
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	root := doc.Content[0]
	for _, each := range []struct {
		path  []string
		line  int
		value string
		whole bool
	}{
		{nil, 1, "", true},
		{[]string{"scene", "count"}, 2, "1", true},
		{[]string{"scene", "stars", "1"}, 5, "b", true},
		{[]string{"scene", "missing"}, 2, "", false},
		{[]string{"scene", "stars", "2"}, 4, "", false},
		{[]string{"scene", "stars", "-1"}, 4, "", false},
		{[]string{"scene", "stars", "x"}, 4, "", false},
		{[]string{"scene", "count", "deeper"}, 2, "1", false},
	} {
		at, whole := nodeAt(root, each.path)
		if whole != each.whole || at.Line != each.line ||
			at.Value != each.value {
			t.Errorf("%q: line %d %q %v", each.path, at.Line, at.Value,
				whole)
		}
	}
}
