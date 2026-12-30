package belt

import (
	"os"
	"testing"

	"github.com/mad01/moon-kit/adrcheck"
)

// TestDecisionRecordPointers fails on a docs/adr pointer that names no record,
// and on an accepted record nothing outside docs/adr points at.
func TestDecisionRecordPointers(t *testing.T) {
	problems, err := adrcheck.Check(os.DirFS("."))
	if err != nil {
		t.Fatalf("checking the repository: %v", err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}
