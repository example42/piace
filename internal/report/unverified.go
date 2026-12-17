package report

import (
	"bytes"
	"fmt"

	"github.com/example42/piace/internal/model"
)

// unverifiedReasonText says, in words, why PIACE could not verify an item.
func unverifiedReasonText(r model.UnverifiedReason) string {
	switch r {
	case model.UnverifiedSourceContent:
		return "source-backed File content could not be byte-compared"
	case model.UnverifiedHistoricalContent:
		return "the baseline retains no content digest"
	case model.UnverifiedSensitiveAbsent:
		return "sensitive parameter the PuppetDB baseline cannot hold"
	}
	return string(r)
}

func unverifiedNodes(n int) string {
	if n == 1 {
		return "1 node"
	}
	return fmt.Sprintf("%d nodes", n)
}

// writeTextUnverified renders the run-level list of unverified parameters.
// It prints nothing when there are none, so a report without the section is
// byte-identical to one rendered before it existed.
func writeTextUnverified(b *bytes.Buffer, items []model.UnverifiedItem) {
	if len(items) == 0 {
		return
	}
	textf(b, "\n%s (%d):\n", UnverifiedLabel, len(items))
	textf(b, "  %s\n", UnverifiedNote)
	for _, item := range items {
		textf(b, "  %s %s: %s (%s)\n", item.Identity, item.Parameter, unverifiedReasonText(item.Reason), unverifiedNodes(item.Nodes))
	}
}
