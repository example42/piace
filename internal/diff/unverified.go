package diff

import (
	"github.com/example42/piace/internal/config"
	"github.com/example42/piace/internal/filecontent"
	"github.com/example42/piace/internal/model"
)

// unverifiedNotes records, for one node, the parameters a suppression option
// kept PIACE from verifying and from warning about. It records nothing unless
// the run asked for the list, so a run that did not is unchanged.
type unverifiedNotes struct {
	on    bool
	items []model.UnverifiedItem
}

func (n *unverifiedNotes) add(identity model.ResourceIdentity, parameter string, reason model.UnverifiedReason) {
	if n.on {
		n.items = append(n.items, model.UnverifiedItem{Identity: identity, Parameter: parameter, Reason: reason})
	}
}

// options returns base with OnSuppressed recording File content for identity.
// File content spans content, source and checksum parameters, so it is
// reported under the one label the differ already uses for it.
func (n *unverifiedNotes) options(base filecontent.Options, identity model.ResourceIdentity) filecontent.Options {
	if !n.on {
		return base
	}
	base.OnSuppressed = func(reason model.UnverifiedReason) {
		n.add(identity, contentBearingParameter, reason)
	}
	return base
}

// withoutExcluded drops items for resources an exclusion rule covers: an
// excluded resource is one the operator has said not to review, so listing
// it as unverified would be noise.
func withoutExcluded(items []model.UnverifiedItem, rules []config.ExclusionRule) []model.UnverifiedItem {
	var kept []model.UnverifiedItem
	for _, item := range items {
		excluded := false
		for _, rule := range rules {
			if matchesExclusionRule(rule, item.Identity) {
				excluded = true
				break
			}
		}
		if !excluded {
			kept = append(kept, item)
		}
	}
	return kept
}
