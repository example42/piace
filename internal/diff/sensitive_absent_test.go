package diff

import (
	"context"
	"strings"
	"testing"

	"github.com/example42/piace/internal/config"
	"github.com/example42/piace/internal/filecontent"
	"github.com/example42/piace/internal/model"
)

func runWithPolicy(t *testing.T, policy config.AbsentFromBaselinePolicy, before, after model.NormalizedCatalog) (model.NodeDiff, []model.Diagnostic) {
	t.Helper()
	return Diff(context.Background(), target(nil, nil), before, after, nil, filecontent.Options{}, Options{SensitiveAbsentFromBaseline: policy})
}

// A PuppetDB baseline never holds a sensitive parameter, so the candidate's
// sensitive parameter is "absent" from it whether or not anything changed.
func TestSensitiveAbsentFromPuppetDBBaseline(t *testing.T) {
	for _, form := range []string{"list", "wrapper"} {
		candidate := resource("Class", "App", map[string]any{"mode": "on"})
		switch form {
		case "list":
			candidate.Parameters["access_key"] = "new-secret"
			candidate.SensitiveParameters = []string{"access_key"}
		case "wrapper":
			candidate.Parameters["access_key"] = sensitive("new-secret")
		}
		baseline := resource("Class", "App", map[string]any{"mode": "on"})

		// The default policy keeps the existing behaviour, which for a Pcore
		// wrapper already includes the "stringified form not measured"
		// fidelity warning; the new policies replace both the difference and
		// that warning.
		reportWarnings := 0
		if form == "wrapper" {
			reportWarnings = 1
		}
		for _, tc := range []struct {
			policy       config.AbsentFromBaselinePolicy
			wantChange   bool
			wantWarnings int
		}{
			{"", true, reportWarnings},
			{config.AbsentFromBaselineReport, true, reportWarnings},
			{config.AbsentFromBaselineWarn, false, 1},
			{config.AbsentFromBaselineIgnore, false, 0},
		} {
			t.Run(form+"/"+string(tc.policy), func(t *testing.T) {
				nd, ds := runWithPolicy(t, tc.policy,
					stringifiedCatalog(catalog([]model.Resource{baseline}, nil)),
					catalog([]model.Resource{candidate}, nil))
				if got := len(nd.ResourceChanges) == 1; got != tc.wantChange || nd.HasDifference != tc.wantChange {
					t.Fatalf("changes = %+v, HasDifference = %v", nd.ResourceChanges, nd.HasDifference)
				}
				if len(ds) != tc.wantWarnings {
					t.Fatalf("diagnostics = %+v", ds)
				}
				for _, d := range ds {
					if d.Severity != model.SeverityWarning || !strings.Contains(d.Message, "Class[App] access_key") || strings.Contains(d.Message, "secret") {
						t.Errorf("unsafe or misdescribed diagnostic: %+v", d)
					}
				}
			})
		}
	}
}

// Every case here would be a real or unverifiable difference, so it must
// stay reported even when the policy hides the stripped-parameter case.
func TestSensitiveAbsentPolicyKeepsEveryOtherDifference(t *testing.T) {
	sensitiveCandidate := func(params map[string]any) model.Resource {
		r := resource("Class", "App", params)
		r.SensitiveParameters = []string{"access_key"}
		return r
	}
	for _, tc := range []struct {
		name             string
		baseline         model.NormalizedCatalog
		candidate        model.NormalizedCatalog
		wantUnverifiable int
	}{
		{
			"baseline is not from PuppetDB",
			catalog([]model.Resource{resource("Class", "App", map[string]any{})}, nil),
			catalog([]model.Resource{sensitiveCandidate(map[string]any{"access_key": "s"})}, nil),
			0,
		},
		{
			"baseline holds the parameter",
			stringifiedCatalog(catalog([]model.Resource{resource("Class", "App", map[string]any{"access_key": "plain-old"})}, nil)),
			catalog([]model.Resource{sensitiveCandidate(map[string]any{"access_key": "s"})}, nil),
			0,
		},
		{
			"candidate parameter is not sensitive",
			stringifiedCatalog(catalog([]model.Resource{resource("Class", "App", map[string]any{})}, nil)),
			catalog([]model.Resource{resource("Class", "App", map[string]any{"access_key": "plain-new"})}, nil),
			0,
		},
		{
			"parameter removed by the candidate",
			stringifiedCatalog(catalog([]model.Resource{resource("Class", "App", map[string]any{"access_key": "old"})}, nil)),
			catalog([]model.Resource{resource("Class", "App", map[string]any{})}, nil),
			0,
		},
		{
			"both catalogs are PuppetDB's",
			stringifiedCatalog(catalog([]model.Resource{resource("Class", "App", map[string]any{})}, nil)),
			stringifiedCatalog(catalog([]model.Resource{sensitiveCandidate(map[string]any{"access_key": "s"})}, nil)),
			0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nd, ds := runWithPolicy(t, config.AbsentFromBaselineIgnore, tc.baseline, tc.candidate)
			if len(nd.ResourceChanges) != 1 || !nd.HasDifference {
				t.Fatalf("difference was hidden: %+v", nd.ResourceChanges)
			}
			if len(ds) != tc.wantUnverifiable {
				t.Fatalf("diagnostics = %+v", ds)
			}
		})
	}
}

func TestSensitiveAbsentPolicyOnlyHidesTheStrippedParameter(t *testing.T) {
	baseline := resource("Class", "App", map[string]any{"mode": "old"})
	candidate := resource("Class", "App", map[string]any{"mode": "new", "access_key": sensitive("s")})
	nd, ds := runWithPolicy(t, config.AbsentFromBaselineWarn,
		stringifiedCatalog(catalog([]model.Resource{baseline}, nil)), catalog([]model.Resource{candidate}, nil))
	if len(nd.ResourceChanges) != 1 || nd.ResourceChanges[0].Parameter != "mode" || !nd.HasDifference {
		t.Fatalf("changes = %+v", nd.ResourceChanges)
	}
	if len(ds) != 1 {
		t.Fatalf("diagnostics = %+v", ds)
	}
}
