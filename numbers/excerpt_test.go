package numbers_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
)

func TestSourceExcerptSurvivesTheNumbersReader(t *testing.T) {
	read, err := numbers.Read("leaves.yml", []byte(`numbers:
  - name: needle-minimum
    value: 1
    unit: cm
    says: lower endpoint of the quoted range
    kind: measured
    source:
      key: botanical-description
      where: foliage paragraph
      text: "1"
      excerpt: "1-2 cm long"
`))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := read.Get("needle-minimum")
	if err != nil || entry.From() == nil || entry.From().Excerpt() != "1-2 cm long" || entry.From().Text() != "1" {
		t.Fatal("lost the source excerpt")
	}
}
