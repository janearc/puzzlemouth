package mockconsumer

import (
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/pzmtest"
	"go.uber.org/mock/gomock"
	"testing"
)

func expectLookup(controller *gomock.Controller) *pzm.Tool {
	store := NewMockStore(controller)
	store.EXPECT().Lookup("key").Return("value")
	return tool(store)
}
func TestExpectedCall(t *testing.T) {
	result := pzmtest.Run(t, expectLookup, pzmtest.NewFixture("lookup"))
	if result.Code() != 0 || result.Output() != "value" || result.Errors() != "" {
		t.Fatal(result)
	}
}
func TestMissingCall(t *testing.T) {
	result := pzmtest.Run(t, expectLookup, pzmtest.NewFixture("--help"))
	if result.Code() != 0 || result.Errors() != "" {
		t.Fatal(result)
	}
	// Test cleanup must report that the declared expectation was never reached.
}
