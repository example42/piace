package diff

import (
	"context"
	"reflect"
	"testing"

	"github.com/example42/piace/internal/config"
	"github.com/example42/piace/internal/filecontent"
	"github.com/example42/piace/internal/model"
)

func runListing(t *testing.T, policy config.AbsentFromBaselinePolicy, list bool, before, after model.NormalizedCatalog, rules []config.ExclusionRule) model.NodeDiff {
	t.Helper()
	nd, _ := Diff(context.Background(), target(rules, nil), before, after, nil,
		filecontent.Options{SuppressSourceContentWarnings: true},
		Options{SensitiveAbsentFromBaseline: policy, ListUnverified: list})
	return nd
}

func TestUnverifiedItemsAreRecordedOnlyWhenAsked(t *testing.T) {
	file := resource("File", "/dir", map[string]any{"source": "puppet:///modules/app/dir", "recurse": true})
	class := resource("Class", "App", map[string]any{})
	candidateClass := resource("Class", "App", map[string]any{})
	candidateClass.SensitiveParameters = []string{"access_key"}
	candidateClass.Parameters["access_key"] = "s3cret"
	before := stringifiedCatalog(catalog([]model.Resource{file, class}, nil))
	after := catalog([]model.Resource{file, candidateClass}, nil)

	want := []model.UnverifiedItem{
		{Identity: model.ResourceIdentity{Type: "File", Title: "/dir"}, Parameter: "content", Reason: model.UnverifiedSourceContent},
		{Identity: model.ResourceIdentity{Type: "Class", Title: "App"}, Parameter: "access_key", Reason: model.UnverifiedSensitiveAbsent},
	}
	// File sorts after Class in the resource walk, so compare as sets.
	got := runListing(t, config.AbsentFromBaselineIgnore, true, before, after, nil).Unverified
	if len(got) != 2 || !(reflect.DeepEqual(got, want) || reflect.DeepEqual(got, []model.UnverifiedItem{want[1], want[0]})) {
		t.Fatalf("unverified = %+v", got)
	}

	if got := runListing(t, config.AbsentFromBaselineIgnore, false, before, after, nil).Unverified; got != nil {
		t.Fatalf("recorded without being asked: %+v", got)
	}

	// `warn` already says so as a warning, so it must not be listed as well.
	got = runListing(t, config.AbsentFromBaselineWarn, true, before, after, nil).Unverified
	if len(got) != 1 || got[0].Identity.Type != "File" {
		t.Fatalf("warn policy listed its own warning: %+v", got)
	}
}

func TestUnverifiedItemsSkipExcludedResources(t *testing.T) {
	file := resource("File", "/var/cache/dir", map[string]any{"source": "puppet:///modules/app/dir", "recurse": true})
	cat := catalog([]model.Resource{file}, nil)
	got := runListing(t, "", true, stringifiedCatalog(cat), cat,
		[]config.ExclusionRule{{Type: "File", Title: "/var/cache/*"}}).Unverified
	if got != nil {
		t.Fatalf("excluded resource was listed: %+v", got)
	}
}
