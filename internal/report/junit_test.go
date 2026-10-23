package report

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/example42/piace/internal/exitcode"
	"github.com/example42/piace/internal/model"
)

func TestJUnitOutcomeMapping(t *testing.T) {
	r := model.NewResult("test", "2026-10-08T12:00:00Z")
	r.Targets = []model.TargetResult{
		{Certname: "clean", NodeDiff: &model.NodeDiff{}},
		{Certname: "allowed", NodeDiff: &model.NodeDiff{HasDifference: true}},
		{Certname: "policy", Config: &model.ConfigProvenance{FailOnDiff: true}, NodeDiff: &model.NodeDiff{HasDifference: true}},
		{Certname: "compile", Diagnostics: []model.Diagnostic{{Severity: model.SeverityError, Operation: model.OperationRequestCandidate, Message: "compilation rejected"}}},
		{Certname: "operational", Diagnostics: []model.Diagnostic{{Severity: model.SeverityError, Operation: model.OperationLoadBaseline, Message: "baseline unavailable"}}},
	}
	r.Reduce()
	data, err := JUnit(r, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got junitSuites
	if err := xml.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid XML: %v\n%s", err, data)
	}
	if got.Tests != 5 || got.Failures != 1 || got.Errors != 2 || got.Suite.Tests != 5 || got.Suite.Failures != 1 || got.Suite.Errors != 2 {
		t.Fatalf("incorrect counts: %+v", got)
	}
	if got.Suite.Name != "piace.compare" || got.Suite.Timestamp != r.Invocation.TimestampUTC || len(got.Suite.Cases) != 5 {
		t.Fatalf("incorrect suite: %+v", got.Suite)
	}
	for i, c := range got.Suite.Cases {
		if c.Name != r.Targets[i].Certname || c.Classname != "piace.target" {
			t.Errorf("case identity = %s/%s", c.Classname, c.Name)
		}
		if (c.Failure != nil) != (i == 2) || (c.Error != nil) != (i >= 3) {
			t.Errorf("incorrect outcome for %s: %+v", c.Name, c)
		}
		if c.Error != nil && !strings.Contains(c.Error.Details, r.Targets[i].Diagnostics[0].Message) {
			t.Errorf("missing error details for %s", c.Name)
		}
	}
	if !bytes.HasPrefix(data, []byte(xml.Header)) || !bytes.HasSuffix(data, []byte("\n")) {
		t.Errorf("missing XML declaration or trailing newline")
	}
}

func TestJUnitRunDiagnostics(t *testing.T) {
	for _, severity := range []model.DiagnosticSeverity{model.SeverityWarning, model.SeverityError} {
		t.Run(string(severity), func(t *testing.T) {
			r := model.NewResult("test", "")
			r.Targets = []model.TargetResult{{Certname: "policy", Config: &model.ConfigProvenance{FailOnDiff: true}, NodeDiff: &model.NodeDiff{HasDifference: true}}}
			r.Diagnostics = []model.Diagnostic{{Severity: severity, Operation: model.OperationEstimateImpact, Message: "impact query unavailable"}}
			r.Reduce()
			data, err := JUnit(r, nil, JUnitOptions{})
			if err != nil {
				t.Fatal(err)
			}
			var got junitSuites
			if err := xml.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Suite.Cases) != 2 || got.Failures != 1 {
				t.Fatalf("incorrect cases: %+v", got)
			}
			wantErrors := 0
			if severity == model.SeverityError {
				wantErrors = 1
			}
			if got.Errors != wantErrors || got.Suite.Errors != wantErrors {
				t.Errorf("errors = %d/%d, want %d", got.Errors, got.Suite.Errors, wantErrors)
			}
			c := got.Suite.Cases[1]
			if c.Name != "run diagnostics" || c.Classname != "piace.run" || c.Failure != nil || (c.Error != nil) != (severity == model.SeverityError) {
				t.Errorf("incorrect run diagnostic classification: %+v", c)
			}
			if !strings.Contains(c.Output, "impact query unavailable") {
				t.Error("run diagnostic missing")
			}
		})
	}
}

func TestJUnitEvidenceAndRoundTrip(t *testing.T) {
	r := sampleResult()
	r.Targets[0].NodeDiff.ResourceChanges[0].Identity.Title = "<notify>&\"日本語\x00\x1b"
	first, err := JUnit(r, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got junitSuites
	if err := xml.Unmarshal(first, &got); err != nil {
		t.Fatalf("invalid XML: %v", err)
	}
	output := got.Suite.Cases[0].Output
	for _, want := range []string{"<notify>&\"日本語", `\x00`, `\x1b`, model.RedactedValue, model.V3TrustedFactWarning, "Class[a] -> Class[b]", "sha256 aaaa -> bbbb"} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in case output:\n%s", want, output)
		}
	}
	if !strings.Contains(got.Suite.Output, ImpactEstimateLabel) || !strings.Contains(got.Suite.Output, ImpactEstimateNote) {
		t.Error("impact labelling missing")
	}
	stored, err := JSON(r)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	second, err := JUnit(decoded, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("JUnit differs after JSON round trip")
	}
}

func TestJUnitEmptyResultAndUnknownOutcome(t *testing.T) {
	r := model.NewResult("test", "")
	r.Reduce()
	data, err := JUnit(r, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got junitSuites
	if err := xml.Unmarshal(data, &got); err != nil || got.Tests != 0 || len(got.Suite.Cases) != 0 {
		t.Fatalf("empty result: %+v, %v", got, err)
	}
	r.Targets = []model.TargetResult{{Certname: "node", Outcome: exitcode.Outcome("unknown")}}
	if _, err := JUnit(r, nil, JUnitOptions{}); err == nil {
		t.Fatal("unknown outcome silently passed")
	}
}

func junitOptionsFixture() model.Result {
	r := model.NewResult("test", "2026-10-08T12:00:00Z")
	r.Targets = []model.TargetResult{
		{Certname: "clean", NodeDiff: &model.NodeDiff{}},
		{Certname: "allowed", NodeDiff: &model.NodeDiff{HasDifference: true}},
		{Certname: "policy", Config: &model.ConfigProvenance{FailOnDiff: true}, NodeDiff: &model.NodeDiff{HasDifference: true}},
	}
	r.ImpactEstimates = []model.ImpactEstimate{{
		Identity: model.ResourceIdentity{Type: "Service", Title: "nginx"},
		Status:   model.ImpactStatusCompleted, Certnames: []string{"web-01"}, ResultCount: 1,
	}}
	r.Reduce()
	return r
}

func decodeJUnit(t *testing.T, data []byte) junitSuites {
	t.Helper()
	var got junitSuites
	if err := xml.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid XML: %v\n%s", err, data)
	}
	return got
}

func TestJUnitDefaultOptionsAddNothing(t *testing.T) {
	r := junitOptionsFixture()
	a := sampleAssessment()
	plain, err := JUnit(r, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	withAssessment, err := JUnit(r, &a, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain, withAssessment) {
		t.Fatal("an assessment changed the report without AssessmentCase")
	}
	got := decodeJUnit(t, plain)
	if len(got.Suite.Cases) != 3 || got.Errors != 0 || got.Failures != 1 {
		t.Fatalf("default report changed: %+v", got)
	}
	for _, c := range got.Suite.Cases {
		if c.Name == "allowed" && c.Error != nil {
			t.Fatal("default report has an error element on a passing case")
		}
	}
}

func TestJUnitDetailsAsError(t *testing.T) {
	r := junitOptionsFixture()
	data, err := JUnit(r, nil, JUnitOptions{DetailsAsError: true})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeJUnit(t, data)
	for _, c := range got.Suite.Cases {
		switch c.Name {
		case "clean":
			if c.Error != nil || c.Failure != nil {
				t.Errorf("clean case carries a problem element: %+v", c)
			}
		case "allowed":
			if c.Error == nil || c.Error.Type != string(exitcode.OutcomeDifferencesAllowed) {
				t.Fatalf("allowed case has no surfaced error: %+v", c)
			}
			// Multi-line evidence must survive the attribute round trip.
			if c.Error.Message != c.Output || !strings.Contains(c.Error.Message, "\n") {
				t.Errorf("message = %q, want the case output %q", c.Error.Message, c.Output)
			}
		case "policy":
			if c.Failure == nil || c.Failure.Message != c.Output {
				t.Errorf("failure message does not carry the output: %+v", c.Failure)
			}
		}
	}
	// The counters still state the real outcomes.
	if got.Errors != 0 || got.Failures != 1 || got.Suite.Errors != 0 {
		t.Fatalf("surfaced evidence was counted as errors: %+v", got)
	}
}

func TestJUnitImpactAndAssessmentCases(t *testing.T) {
	r := junitOptionsFixture()
	a := sampleAssessment()
	opts := JUnitOptions{DetailsAsError: true, ImpactCase: true, AssessmentCase: true}
	data, err := JUnit(r, &a, opts)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeJUnit(t, data)
	n := len(got.Suite.Cases)
	if n != 5 || got.Tests != 5 {
		t.Fatalf("cases = %d, tests = %d, want 5", n, got.Tests)
	}
	impact, assessment := got.Suite.Cases[3], got.Suite.Cases[4]
	if impact.Classname != "piace.impact" || !strings.Contains(impact.Output, "Service[nginx]") || impact.Error == nil || impact.Error.Message != impact.Output {
		t.Errorf("impact case = %+v", impact)
	}
	if assessment.Classname != "piace.assessment" || !strings.Contains(assessment.Output, "risk: medium") || assessment.Error == nil {
		t.Errorf("assessment case = %+v", assessment)
	}
	if got.Errors != 0 {
		t.Errorf("info cases were counted as errors: %d", got.Errors)
	}

	// Without a surfaced error the cases still exist, in system-out only.
	data, err = JUnit(r, &a, JUnitOptions{ImpactCase: true, AssessmentCase: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range decodeJUnit(t, data).Suite.Cases {
		if c.Error != nil && c.Classname != "piace.target" {
			t.Errorf("%s has an error element without DetailsAsError", c.Classname)
		}
	}

	// No estimates and no assessment: no cases.
	r.ImpactEstimates = nil
	data, err = JUnit(r, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(decodeJUnit(t, data).Suite.Cases); n != 3 {
		t.Errorf("cases = %d, want 3", n)
	}
}
