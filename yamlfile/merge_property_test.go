// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package yamlfile_test

import (
	"fmt"
	"testing"

	"github.com/janearc/puzzlemouth/yamlfile"
	"pgregory.net/rapid"
)

// An explicit typed key must shadow every merged spelling of that key. The
// same non-integral value is refused when it belongs to the other key.
//
//	tests: yamlfile.Read
//	behaviour: an explicit typed key shadows merged spellings of it, in either order
//	ft:id=yamlfile.merge_property.typed_merge_order_and_rollback
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTypedMergeOrderAndRollback(t *testing.T) { rapid.Check(t, checkMergePrecedence) }

func checkMergePrecedence(trial *rapid.T) {
	truth := []string{"true", "True", "TRUE", "yes", "on", "y"}
	explicit := rapid.SampledFrom(truth).Draw(trial, "explicit")
	inherited := rapid.SampledFrom(truth).Draw(trial, "inherited")
	count := rapid.Int16().Draw(trial, "count")
	untouched := rapid.Int16().Draw(trial, "default")
	mergeFirst := rapid.Bool().Draw(trial, "mergeFirst")
	for _, key := range []string{inherited, "false"} {
		entry := fmt.Sprintf("%s: %d", explicit, count)
		merge := fmt.Sprintf("<<: {%s: 1.5}", key)
		document := entry + "\n" + merge
		if mergeFirst {
			document = merge + "\n" + entry
		}
		source := map[bool]int16{false: untouched}
		cfg := source
		err := yamlfile.Read("flags.yml", []byte(document), &cfg)
		if key == "false" {
			if err == nil || len(cfg) != singleton || cfg[false] != untouched {
				trial.Fatalf("unshadowed fraction in %q: got %v, err %v", document, cfg, err)
			}
		} else if err != nil || len(cfg) != pairSize || cfg[true] != count || cfg[false] != untouched {
			trial.Fatalf("shadowed fraction in %q: got %v, err %v", document, cfg, err)
		}
		if len(source) != singleton || source[false] != untouched {
			trial.Fatalf("update to %q changed source map %v", document, source)
		}
	}
}
