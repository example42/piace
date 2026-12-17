package model

import "sort"

// UnverifiedReason says why PIACE could not verify one resource parameter
// whose warning a configuration option suppressed.
type UnverifiedReason string

const (
	// UnverifiedSourceContent is File content backed by a `source` whose
	// bytes could not be compared (suppress_source_warnings).
	UnverifiedSourceContent UnverifiedReason = "source_content"
	// UnverifiedHistoricalContent is File content the baseline retains no
	// digest for (suppress_historical_warnings).
	UnverifiedHistoricalContent UnverifiedReason = "historical_content"
	// UnverifiedSensitiveAbsent is a parameter the candidate marks
	// sensitive and a PuppetDB baseline cannot hold
	// (sensitive.absent_from_baseline: ignore).
	UnverifiedSensitiveAbsent UnverifiedReason = "sensitive_absent"
)

// KnownUnverifiedReason reports whether r is a reason this version writes.
func KnownUnverifiedReason(r UnverifiedReason) bool {
	switch r {
	case UnverifiedSourceContent, UnverifiedHistoricalContent, UnverifiedSensitiveAbsent:
		return true
	}
	return false
}

// UnverifiedItem is one resource parameter PIACE could not verify and whose
// warning was suppressed. Parameter is the catalog parameter name, or
// `content` for File content evidence, which spans content, source and
// checksum parameters. It carries no value.
//
// Nodes is the number of targets the item was seen on; it is set only on
// the run-level list, not on the per-target items NodeDiff.Unverified holds.
type UnverifiedItem struct {
	Identity  ResourceIdentity `json:"identity"`
	Parameter string           `json:"parameter"`
	Reason    UnverifiedReason `json:"reason"`
	Nodes     int              `json:"nodes,omitempty"`
}

// CollectUnverified folds every target's unverified items into the run-level
// list: one entry per (identity, parameter, reason), with the number of
// targets it appeared on, in a stable order. It is nil when there are none.
func CollectUnverified(targets []TargetResult) []UnverifiedItem {
	type key struct {
		identity  ResourceIdentity
		parameter string
		reason    UnverifiedReason
	}
	counts := map[key]int{}
	for _, t := range targets {
		if t.NodeDiff == nil {
			continue
		}
		seen := map[key]bool{}
		for _, item := range t.NodeDiff.Unverified {
			k := key{item.Identity, item.Parameter, item.Reason}
			if seen[k] {
				continue
			}
			seen[k] = true
			counts[k]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]UnverifiedItem, 0, len(counts))
	for k, n := range counts {
		out = append(out, UnverifiedItem{Identity: k.identity, Parameter: k.parameter, Reason: k.reason, Nodes: n})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Identity.Type != b.Identity.Type {
			return a.Identity.Type < b.Identity.Type
		}
		if a.Identity.Title != b.Identity.Title {
			return a.Identity.Title < b.Identity.Title
		}
		if a.Parameter != b.Parameter {
			return a.Parameter < b.Parameter
		}
		return a.Reason < b.Reason
	})
	return out
}
