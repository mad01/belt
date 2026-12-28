package belt

import (
	"os"
	"strings"
	"testing"

	"github.com/mad01/thismoon/kit/adrcheck"
)

// TestDecisionRecordPointers fails on a docs/adr pointer that names no record,
// and on an accepted record nothing outside docs/adr points at.
//
// adrcheck reads a full URL as a pointer that starts at its "//". Those link
// to records in the thismoon repo, which this checkout cannot resolve.
func TestDecisionRecordPointers(t *testing.T) {
	problems, err := adrcheck.Check(os.DirFS("."))
	if err != nil {
		t.Fatalf("checking the repository: %v", err)
	}
	for _, p := range problems {
		if strings.HasPrefix(p.Message, "//github.com/mad01/thismoon/") {
			continue
		}
		t.Error(p)
	}
}
