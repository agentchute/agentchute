package hubclient

import (
	"strings"
	"testing"

	"github.com/agentchute/agentchute/internal/hubwire"
)

func TestOwedItemRejectsInvalidIdentity(t *testing.T) {
	for _, row := range []string{
		`{"to":"alice","from":"bob","seq":7}`,
		`{"to":"alice","from":"bob","stamp":"20260730T182415123456Z","suffix":"bad"}`,
	} {
		ev, err := eventOf(hubwire.RawFrame{T: "owed-item", Control: []byte(row)})
		if err == nil || !strings.Contains(err.Error(), "invalid owed-item identity") || ev.Owed != nil {
			t.Fatalf("decoded %s as %+v with error %v", row, ev, err)
		}
	}
}
