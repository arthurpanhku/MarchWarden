package workbench

import (
	"net/http"

	"github.com/arthurpanhku/Warden/internal/egresslog"
)

// egressRefusals serves what the network gate turned away. The safety report
// says how the environment is configured; this says what it actually tried
// to reach and was refused, which is the part an audit asks for.
//
// The destinations are not redacted here as they are in the diagnostic
// bundle: that bundle is made to be shared, while this is the operator
// looking at their own environment, and a refusal without its destination is
// no evidence at all.
func (s *Server) egressRefusals(w http.ResponseWriter, r *http.Request) {
	entries, err := egresslog.New(s.profile).Entries()
	if err != nil {
		requestError(w, err)
		return
	}
	folded := egresslog.Fold(entries)
	if folded == nil {
		folded = []egresslog.Summary{}
	}
	jsonReply(w, map[string]any{
		"destinations": folded,
		"attempts":     egresslog.Attempts(folded),
	})
}
