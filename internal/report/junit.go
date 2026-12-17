package report

import (
	"bytes"
	"encoding/xml"
	"fmt"

	"github.com/example42/piace/internal/assess"
	"github.com/example42/piace/internal/exitcode"
	"github.com/example42/piace/internal/model"
)

type junitSuites struct {
	XMLName  xml.Name   `xml:"testsuites"`
	Tests    int        `xml:"tests,attr"`
	Failures int        `xml:"failures,attr"`
	Errors   int        `xml:"errors,attr"`
	Suite    junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name      string      `xml:"name,attr"`
	Tests     int         `xml:"tests,attr"`
	Failures  int         `xml:"failures,attr"`
	Errors    int         `xml:"errors,attr"`
	Timestamp string      `xml:"timestamp,attr,omitempty"`
	Cases     []junitCase `xml:"testcase"`
	Output    string      `xml:"system-out"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Failure   *junitProblem `xml:"failure,omitempty"`
	Error     *junitProblem `xml:"error,omitempty"`
	Output    string        `xml:"system-out"`
	// surfaced marks an Error that only carries evidence for a passing
	// case. It is not a problem, so the suite counters must not count it.
	surfaced bool
}

type junitProblem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Details string `xml:",chardata"`
}

// JUnitOptions selects what the JUnit report carries beyond the default. It
// is separate from Options because it changes the document's shape, not just
// how much of a section is printed. The zero value is the default report.
type JUnitOptions struct {
	// DetailsAsError also writes each case's evidence as the message of an
	// error element. Some consumers (Azure Pipelines) show only failure and
	// error elements and never system-out, so a passing case with changes
	// would otherwise display nothing. Those consumers then report the
	// affected cases as errored; the suite counters still state the real
	// outcomes. Clean targets have nothing to show and are left alone.
	DetailsAsError bool
	// ImpactCase adds a piace.impact case holding the run-level impact
	// estimates, and the same section in the suite output.
	ImpactCase bool
	// AssessmentCase adds a piace.assessment case holding the change
	// assessment, when one is supplied.
	AssessmentCase bool
}

// JUnit maps the already classified outcomes to CI test cases. Allowed
// differences pass because fail_on_diff is the policy that decides failure.
//
// a is the advisory change assessment `piace explain` supplies, or nil. It
// is rendered only when opts.AssessmentCase is set.
func JUnit(r model.Result, a *assess.Assessment, opts JUnitOptions) ([]byte, error) {
	suite := junitSuite{Name: "piace.compare", Timestamp: r.Invocation.TimestampUTC}
	for _, target := range r.Targets {
		var output bytes.Buffer
		writeTextTargets(&output, []model.TargetResult{target})
		// Edge-only differences must explain a failure even though the text
		// renderer normally omits edges for a compact CI log.
		if target.NodeDiff != nil {
			for _, change := range target.NodeDiff.EdgeChanges {
				textf(&output, "    %s %s -> %s\n", change.Kind, change.Edge.Source, change.Edge.Target)
			}
		}
		c, err := newJUnitCase(target.Certname, "piace.target", target.Outcome, output.String(), opts)
		if err != nil {
			return nil, err
		}
		suite.Cases = append(suite.Cases, c)
	}
	if len(r.Diagnostics) > 0 {
		// Reducing only run diagnostics avoids attributing a target's failure
		// to the synthetic run case as well.
		run := model.Result{Diagnostics: r.Diagnostics}
		run.Finalize()
		var output bytes.Buffer
		writeTextRunDiagnostics(&output, r.Diagnostics)
		c, err := newJUnitCase("run diagnostics", "piace.run", run.Outcome, output.String(), opts)
		if err != nil {
			return nil, err
		}
		suite.Cases = append(suite.Cases, c)
	}
	if len(r.Unverified) > 0 {
		var output bytes.Buffer
		writeTextUnverified(&output, r.Unverified)
		suite.Cases = append(suite.Cases, newJUnitInfoCase("not verified", "piace.unverified", "unverified", output.String(), opts))
	}
	if opts.ImpactCase && len(r.ImpactEstimates) > 0 {
		var output bytes.Buffer
		writeTextImpact(&output, r.ImpactEstimates, Options{ImpactNodes: true})
		suite.Cases = append(suite.Cases, newJUnitInfoCase("impact estimate", "piace.impact", "impact_estimate", output.String(), opts))
	}
	// The assessment comes last, after every deterministic case, for the
	// reason writeTextAssessment gives.
	if opts.AssessmentCase && a != nil {
		var output bytes.Buffer
		writeTextAssessment(&output, a)
		suite.Cases = append(suite.Cases, newJUnitInfoCase("change assessment", "piace.assessment", "change_assessment", output.String(), opts))
	}
	for _, c := range suite.Cases {
		if c.Failure != nil {
			suite.Failures++
		}
		if c.Error != nil && !c.surfaced {
			suite.Errors++
		}
	}
	suite.Tests = len(suite.Cases)
	var output bytes.Buffer
	textf(&output, "PIACE %s\noutcome: %s (exit %d)\n", r.Invocation.ToolVersion, r.Outcome, r.ExitCode)
	for _, reason := range r.Reasons {
		textf(&output, "  reason: %s\n", reason)
	}
	writeTextAggregate(&output, r.Aggregate)
	writeTextImpact(&output, r.ImpactEstimates, Options{ImpactNodes: true})
	if opts.AssessmentCase {
		writeTextAssessment(&output, a)
	}
	suite.Output = output.String()
	document := junitSuites{Tests: suite.Tests, Failures: suite.Failures, Errors: suite.Errors, Suite: suite}
	data, err := xml.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding JUnit report: %w", err)
	}
	return append([]byte(xml.Header), append(data, '\n')...), nil
}

func newJUnitCase(name, classname string, outcome exitcode.Outcome, output string, opts JUnitOptions) (junitCase, error) {
	c := junitCase{Name: name, Classname: classname, Output: output}
	problem := &junitProblem{Message: string(outcome), Type: string(outcome), Details: output}
	if opts.DetailsAsError {
		// The message is the attribute the consumers that hide system-out
		// display, so it carries the evidence instead of repeating the type.
		problem = &junitProblem{Message: output, Type: string(outcome)}
	}
	switch outcome {
	case exitcode.OutcomeClean:
	case exitcode.OutcomeDifferencesAllowed:
		if opts.DetailsAsError {
			c.Error, c.surfaced = problem, true
		}
	case exitcode.OutcomePolicyDisallowedDifference:
		c.Failure = problem
	case exitcode.OutcomeCompilationFailure, exitcode.OutcomeOperationalError:
		c.Error = problem
	default:
		return junitCase{}, fmt.Errorf("encoding JUnit report: unrecognized outcome %q for %s", outcome, name)
	}
	return c, nil
}

// newJUnitInfoCase builds a case that reports evidence and never fails.
func newJUnitInfoCase(name, classname, kind, output string, opts JUnitOptions) junitCase {
	c := junitCase{Name: name, Classname: classname, Output: output}
	if opts.DetailsAsError {
		c.Error, c.surfaced = &junitProblem{Message: output, Type: kind}, true
	}
	return c
}
