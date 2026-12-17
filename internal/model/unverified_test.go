package model

import (
	"reflect"
	"testing"
)

func TestCollectUnverified(t *testing.T) {
	file := ResourceIdentity{Type: "File", Title: "/etc/a"}
	class := ResourceIdentity{Type: "Class", Title: "App"}
	node := func(items ...UnverifiedItem) TargetResult {
		return TargetResult{NodeDiff: &NodeDiff{Unverified: items}}
	}
	content := UnverifiedItem{Identity: file, Parameter: "content", Reason: UnverifiedHistoricalContent}
	key := UnverifiedItem{Identity: class, Parameter: "access_key", Reason: UnverifiedSensitiveAbsent}

	got := CollectUnverified([]TargetResult{
		node(key, content, content), // a repeat on one node counts once
		node(content),
		{}, // a target that was never compared has no NodeDiff
	})
	want := []UnverifiedItem{
		{Identity: class, Parameter: "access_key", Reason: UnverifiedSensitiveAbsent, Nodes: 1},
		{Identity: file, Parameter: "content", Reason: UnverifiedHistoricalContent, Nodes: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if CollectUnverified([]TargetResult{node(), {}}) != nil {
		t.Fatal("an empty run must yield no list")
	}
}
