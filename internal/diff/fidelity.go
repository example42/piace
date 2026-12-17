package diff

import (
	"reflect"

	"github.com/example42/piace/internal/config"
	"github.com/example42/piace/internal/model"
)

// fidelity records whether each side of a comparison holds Pcore rich
// data or the lossy strings Puppet's PuppetDB terminus stores in its
// place. See model.ProjectStringifiedRich for the mechanism and the
// measurement.
//
// When both sides agree, comparison is exact and this does nothing. The
// interesting case is a PuppetDB baseline against a compiled candidate,
// which is the ordinary configuration: one side holds
// `{"__ptype":"Regexp","__pvalue":"^abc$"}` and the other holds
// `"/^abc$/"`, and the only comparison available is at the poorer
// fidelity of the two.
type fidelity struct {
	before, after bool
	// sensitiveAbsent is the run's policy for a sensitive parameter the
	// baseline lacks; see sensitiveAbsentFromBaseline.
	sensitiveAbsent config.AbsentFromBaselinePolicy
	// listUnverified asks for what the suppression options hid to be
	// recorded; see unverifiedNotes.
	listUnverified bool
}

// sensitiveAbsentFromBaseline reports whether a parameter's difference is
// only that a PuppetDB baseline cannot hold it: the baseline is PuppetDB's,
// the compiled candidate has the parameter and marks it sensitive, and the
// baseline has no such parameter. Puppet's terminus deletes sensitive
// parameters before storing a catalog, so that absence is not evidence of
// a change. It is also what a genuinely new sensitive parameter looks like,
// which is why acting on this is opt-in.
//
// Anything else stays a difference: a sensitive parameter the baseline does
// hold (including one that was plain before and is sensitive now), a
// parameter removed in the candidate, and any baseline that is not
// PuppetDB's.
func (f fidelity) sensitiveAbsentFromBaseline(before, after model.Resource, name string) bool {
	if !f.before || f.after {
		return false
	}
	if _, held := before.Parameters[name]; held {
		return false
	}
	value, present := after.Parameters[name]
	return present && (parameterSensitive(after, name) || model.ContainsSensitive(value))
}

// sensitiveAbsentDiagnostic records that a parameter was not reported as a
// difference because the PuppetDB baseline cannot hold it. It names the
// resource and parameter and never a value.
func sensitiveAbsentDiagnostic(certname string, identity model.ResourceIdentity, parameter string) model.Diagnostic {
	return model.Diagnostic{
		Severity:  model.SeverityWarning,
		Operation: model.OperationNormalize,
		Certname:  certname,
		Message: identity.String() + " " + parameter + ": marked sensitive by the candidate and absent from the PuppetDB baseline, " +
			"which never stores sensitive parameters; whether it changed cannot be verified, so it is not reported as a difference",
	}
}

// equal reports whether two values that are not identical are the same
// value seen at two fidelities.
//
// The second return value names a rich type whose stringification this
// codebase has not measured, when one stood in the way of answering.
// The caller reports the difference in that case, which is the safe
// direction: a value PIACE cannot project is a value it cannot claim is
// unchanged.
func (f fidelity) equal(before, after model.Value) (bool, string) {
	if f.before == f.after {
		return false, ""
	}
	rich, stringified := after, before
	if f.after {
		rich, stringified = before, after
	}
	if !model.ContainsRichData(rich) {
		// The two differ for an ordinary reason, and no projection
		// would change that.
		return false, ""
	}
	projected, unmeasured := model.ProjectStringifiedRich(rich)
	if unmeasured != "" {
		return false, unmeasured
	}
	return reflect.DeepEqual(projected, stringified), ""
}

// fidelityDiagnostic reports that a parameter could not be compared
// because one side holds a rich type whose stringified form this
// codebase has not measured. The difference is reported alongside it:
// this says why it may not be one, not that it is not.
//
// The severity is a warning and the operation is normalize. It describes
// the wire representations the two catalogs arrived in, which is
// normalization's subject, and it is not a failure of the run.
func fidelityDiagnostic(certname string, identity model.ResourceIdentity, parameter, typeName string) model.Diagnostic {
	return model.Diagnostic{
		Severity:  model.SeverityWarning,
		Operation: model.OperationNormalize,
		Certname:  certname,
		Message: identity.String() + " " + parameter + ": the two catalogs hold this value at different fidelities, " +
			"and the stringified form of Pcore " + typeName + " has not been measured, so a difference here may be " +
			"representation rather than change",
	}
}
