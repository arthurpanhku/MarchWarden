package workbench

import (
	"net/http"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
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
	// The record and the policy live in the state folder, not the profile,
	// and `warden serve` never passes the line that would put that folder in
	// the environment. Reading the profile answered that nothing had been
	// refused while the record sat unread beside it — the one answer this
	// panel must never give wrongly.
	location, err := warden.GetStorageLocation(s.profile)
	if err != nil {
		requestError(w, err)
		return
	}
	dir, err := warden.ProfileStateDir(s.profile, location.Custom)
	if err != nil {
		requestError(w, err)
		return
	}
	entries, err := egresslog.New(dir).Entries()
	if err != nil {
		requestError(w, err)
		return
	}
	folded := egresslog.Fold(entries)
	if folded == nil {
		folded = []egresslog.Summary{}
	}
	// Whether the destinations are being kept at all. Without it an empty
	// list reads as "the environment reached nothing", which is a different
	// and much stronger claim than "nobody was writing it down".
	recording := false
	mode := netguard.Block
	if policy, err := netguard.LoadManaged(dir); err == nil {
		recording = policy.RecordDestinations
		mode = policy.Mode
	}
	jsonReply(w, map[string]any{
		"destinations":     folded,
		"attempts":         egresslog.Attempts(folded),
		"recordingAllowed": recording,
		"configuredMode":   mode,
		"semantics":        "admission_and_transport_results",
	})
}
