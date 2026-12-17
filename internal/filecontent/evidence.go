package filecontent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"strings"

	"github.com/example42/piace/internal/model"
)

const contentDigestAlgorithm = "sha256"

// Side binds one resource to the catalog evidence it belongs to.
type Side struct {
	Resource model.Resource
	Context  model.ContentContext
}

// Options controls notices without changing evidence resolution or its state.
type Options struct {
	SuppressSourceContentWarnings bool
	// SuppressHistoricalContentWarnings omits the warning that a historical
	// catalog retains no content digest, whatever parameters the resource
	// carries. It keys on the cause, so it also covers files without a
	// `source`, which SuppressSourceContentWarnings deliberately leaves alone.
	SuppressHistoricalContentWarnings bool
	// OnSuppressed, when set, is called once for each warning a suppression
	// option omits, with the reason it was omitted. It lets a caller list
	// what was hidden without the warning itself being reported.
	OnSuppressed func(model.UnverifiedReason)
}

func (o Options) suppressHistoricalWarning(cause error) bool {
	return o.SuppressHistoricalContentWarnings && errors.Is(cause, errHistoricalEvidence)
}

// suppresses reports whether a suppression option omits this warning, and
// tells OnSuppressed why. cause is the evidence error behind the warning, or
// nil when there is none. The source option is tried first, so a
// source-backed file with no historical digest is attributed to it.
func (o Options) suppresses(severity model.DiagnosticSeverity, evidence model.FileContentEvidence, cause error, sides ...Side) bool {
	var reason model.UnverifiedReason
	switch {
	case o.suppressSourceWarning(severity, evidence, sides...):
		reason = model.UnverifiedSourceContent
	case o.suppressHistoricalWarning(cause):
		reason = model.UnverifiedHistoricalContent
	default:
		return false
	}
	if o.OnSuppressed != nil {
		o.OnSuppressed(reason)
	}
	return true
}

func (o Options) suppressSourceWarning(severity model.DiagnosticSeverity, evidence model.FileContentEvidence, sides ...Side) bool {
	if !o.SuppressSourceContentWarnings || severity != model.SeverityWarning {
		return false
	}
	// Two verified digests with different algorithms are a distinct warning,
	// even when the resource also carries a source parameter.
	if (evidence.Before == nil || evidence.Before.Verified) && (evidence.After == nil || evidence.After.Verified) {
		return false
	}
	for _, side := range sides {
		if side.Resource.Parameters["source"] != nil {
			return true
		}
	}
	return false
}

// ValidateContentDigest reports whether d is a digest this package could
// have produced: a supported algorithm and a full hexadecimal value of
// that algorithm's length, optionally carrying Puppet's matching
// `{algorithm}` prefix.
//
// It is exported for the snapshot reader (internal/puppetdb's
// FileSource), which has to reject captured content evidence of an
// unsupported shape when a snapshot is loaded rather than when the
// resource it belongs to is eventually compared: a stored digest that
// can never become evidence is a defect in the snapshot, and reporting
// it as "indeterminate content" at comparison time would describe it as
// missing evidence instead. Validation lives here so there is one
// definition of a supported digest rather than one per reader.
func ValidateContentDigest(d model.ContentDigest) error {
	_, err := validateDigest(d.Algorithm, d.Digest)
	return err
}

// NeedsEvidence also selects unchanged references: a source string is not an
// identity for the bytes served from an environment.
func NeedsEvidence(r model.Resource) bool {
	return r.Identity.Type == "File" && (r.Parameters["content"] != nil || r.Parameters["source"] != nil ||
		r.Parameters["checksum_value"] != nil || r.StaticContent != nil || r.CapturedContent != nil || r.RecursiveContent)
}

// Membership evidence describes only the catalog side that exists. Removing a
// resource from a catalog does not assert that Puppet will delete its file.
func ResolveMembershipEvidence(ctx context.Context, certname string, kind model.ChangeKind, side Side, retriever ContentRetriever, opts Options) (model.FileContentEvidence, *model.Diagnostic) {
	if !managesContent(parameters(side.Resource)) {
		return model.FileContentEvidence{State: model.FileContentNotManaged}, nil
	}
	digest, source, err := ResolveSide(ctx, certname, side, retriever)
	s := &model.FileSideEvidence{Context: side.Context, Source: source, Verified: err == nil}
	e := model.FileContentEvidence{EvidenceSource: source}
	if kind == model.ChangeResourceAdded {
		e.State, e.After = model.FileContentAdded, s
	} else {
		e.State, e.Before = model.FileContentRemoved, s
	}
	if err != nil {
		e.State = model.FileContentIndeterminate
		reason, severity := classifyEvidenceError(err)
		if opts.suppresses(severity, e, err, side) {
			return e, nil
		}
		d := verifyContentDiagnostic(severity, certname, side.Resource.Identity, "resource membership changed; "+reason)
		return e, &d
	}
	e.Algorithm = digest.Algorithm
	if kind == model.ChangeResourceAdded {
		e.AfterDigest = digest.Digest
	} else {
		e.BeforeDigest = digest.Digest
	}
	return e, nil
}

func ResolveFileContentEvidence(ctx context.Context, certname string, identity model.ResourceIdentity, before, after Side, retriever ContentRetriever, opts Options) (model.FileContentEvidence, *model.Diagnostic) {
	bp, ap := parameters(before.Resource), parameters(after.Resource)
	// Checked before any evidence resolution: a side that manages no
	// bytes has no desired content for the other side to be compared
	// against, so there is no content difference to report and no
	// evidence to go looking for. `ensure` itself is not a
	// content-bearing parameter, so a change to it is reported by the
	// ordinary parameter diff.
	if !managesContent(bp) || !managesContent(ap) {
		return model.FileContentEvidence{State: model.FileContentNotManaged}, nil
	}
	referenceChanged := !reflect.DeepEqual(bp["source"], ap["source"])
	e := model.FileContentEvidence{
		State:            model.FileContentIndeterminate,
		Before:           &model.FileSideEvidence{Context: before.Context},
		After:            &model.FileSideEvidence{Context: after.Context},
		ReferenceChanged: referenceChanged,
	}
	if nonByteComparable(before.Resource, bp) || nonByteComparable(after.Resource, ap) {
		if referenceChanged {
			e.State = model.FileContentReferenceChanged
		}
		if opts.suppresses(model.SeverityWarning, e, nil, before, after) {
			return e, nil
		}
		d := verifyContentDiagnostic(model.SeverityWarning, certname, identity, "directory, recursive or non-file source: byte-level content comparison is unsupported; recursive sourceselect rules are not evaluated")
		return e, &d
	}
	b, bs, be := ResolveSide(ctx, certname, before, retriever)
	a, as, ae := ResolveSide(ctx, certname, after, retriever)
	e.Before.Source, e.Before.Verified = bs, be == nil
	e.After.Source, e.After.Verified = as, ae == nil
	if be == nil && ae == nil && b.Algorithm == a.Algorithm {
		e.State = stateFromDigests(b.Digest, a.Digest)
		e.Algorithm, e.BeforeDigest, e.AfterDigest = b.Algorithm, b.Digest, a.Digest
		e.EvidenceSource = bs
		if bs != as {
			e.EvidenceSource = model.FileContentEvidenceMixed
		}
		return e, nil
	}
	// A changed source reference is itself a difference even when bytes
	// cannot be compared. Promote before attaching the diagnostic so the
	// differ emits reference_changed rather than an unverifiable
	// content_indeterminate row.
	if referenceChanged {
		e.State = model.FileContentReferenceChanged
	}
	// Both sides are classified and the more severe answer wins: one
	// side failing to retrieve is a report about this run whatever the
	// other side's evidence looked like. Between two of equal severity
	// the baseline's reason is reported, so a comparison names the side
	// a reader can do something about first.
	reason, severity := "", model.SeverityWarning
	var cause error
	for _, err := range []error{ae, be} {
		if err == nil {
			continue
		}
		// A suppressed baseline warning must not displace a visible
		// candidate warning of the same severity.
		if cause != nil && opts.suppressHistoricalWarning(err) {
			continue
		}
		r, sev := classifyEvidenceError(err)
		if reason == "" || sev == model.SeverityError || severity != model.SeverityError {
			reason, severity, cause = r, sev, err
		}
	}
	if be == nil && ae == nil {
		// Both sides produced valid evidence in different algorithms,
		// which happens when one catalog carries a compiled
		// `checksum => md5` value and the other's bytes were hashed
		// here. Comparing two digests of different algorithms would be
		// comparing two opaque strings, so the comparison is
		// indeterminate. Nothing failed and nothing was refused, so
		// this is a warning: it is the same class as a directory that
		// has no single set of bytes.
		reason, severity, cause = "the two catalogs carry content digests of different algorithms, which cannot be compared", model.SeverityWarning, nil
	}
	if opts.suppresses(severity, e, cause, before, after) {
		return e, nil
	}
	d := verifyContentDiagnostic(severity, certname, identity, reason)
	return e, &d
}

// EvidenceDiagnostic builds the diagnostic for an evidence-resolution
// error, with the safe reason text and the severity this package decides
// for that error.
//
// It is exported for internal/capture, which resolves one side of a live
// catalog and has to report what it could not observe. Capture used to
// obtain that diagnostic by calling ResolveFileContentEvidence again
// with a nil retriever, which reported the absence of a retriever rather
// than the reason the real resolution failed: a catalog holding a File
// with `source => /etc/puppetlabs/puppet/ssl/certs/ca.pem` failed to
// capture at all, with a diagnostic that named neither the source nor
// the reason.
func EvidenceDiagnostic(certname string, identity model.ResourceIdentity, err error) model.Diagnostic {
	reason, severity := classifyEvidenceError(err)
	return verifyContentDiagnostic(severity, certname, identity, reason)
}

// classifyEvidenceError maps an evidence-resolution error to the safe
// reason text a diagnostic carries and the severity that goes with it.
// The reason never quotes a catalog value: a `source` reaches CI logs
// and reports through this text.
//
// The severity separates evidence PIACE could never have had from an
// attempt that failed.
//
// The first is a warning. A historical baseline retains no digest for a
// source-backed File, a directory or recursive source has no single set
// of bytes to hash, a bare local path is served from the agent's own
// filesystem rather than the compiler's file server, and a resource may
// name neither content nor source. None of those is something a run did
// wrong, and all of them are ordinary in a real catalog: the first live
// run against a deployed OpenVox installation on 2026-09-09 produced
// nine of them comparing an environment with itself, and one of them
// stopped a capture from writing a snapshot. They leave the comparison
// unverified (content_indeterminate) and surface as verify_content
// notices; they are not reported as resource differences and do not
// drive fail_on_diff. See internal/diff's handling of
// FileContentIndeterminate and model.ClassifyOutcome.
//
// The second is an error. An invalid checksum in a compiled catalog, a
// source path refused as unsafe, a retrieval that failed against a
// configured retriever, and a missing environment are all reports about
// this run rather than about the shape of the catalog.
func classifyEvidenceError(err error) (string, model.DiagnosticSeverity) {
	switch {
	case errors.Is(err, ErrNonByteComparable):
		return "directory, recursive or non-file source: byte-level content comparison is unsupported; recursive sourceselect rules are not evaluated", model.SeverityWarning
	case errors.Is(err, errHistoricalEvidence):
		return "historical catalog has no retained content digest; current environment bytes cannot verify historical content", model.SeverityWarning
	case errors.Is(err, errUnsupportedSourceScheme):
		return "content source is not an authority-free puppet:/// reference, so the compiler's file server cannot serve its bytes", model.SeverityWarning
	case errors.Is(err, errNoContentOrSource):
		return "resource names neither inline content nor a content source", model.SeverityWarning
	case errors.Is(err, errInvalidChecksum):
		return "invalid content checksum: expected a supported algorithm and a full hexadecimal digest", model.SeverityError
	case errors.Is(err, errUnsafeSourcePath):
		return "content source path was refused rather than resolved against the compiler", model.SeverityError
	}
	return "content retrieval or comparison could not establish comparable bytes for this resource", model.SeverityError
}

// ResolveSide's order applies independently, so inline and captured/static
// evidence can be compared without retrieving either historical side.
func ResolveSide(ctx context.Context, certname string, side Side, retriever ContentRetriever) (DigestEvidence, model.FileContentEvidenceSource, error) {
	p := parameters(side.Resource)
	if nonByteComparable(side.Resource, p) {
		return DigestEvidence{}, "", ErrNonByteComparable
	}
	if content, ok := getStringParam(p, "content"); ok {
		return DigestEvidence{Algorithm: contentDigestAlgorithm, Digest: hashLocalContent(content)}, model.FileContentEvidenceInline, nil
	}
	if value, present := p["checksum_value"]; present && value != nil {
		v, ok := value.(string)
		algorithm := "sha256"
		if raw, present := p["checksum"]; present {
			var valid bool
			algorithm, valid = raw.(string)
			if !valid {
				return DigestEvidence{}, "", errInvalidChecksum
			}
		}
		if !ok {
			return DigestEvidence{}, "", errInvalidChecksum
		}
		d, err := validateDigest(algorithm, v)
		return d, model.FileContentEvidenceCompiledChecksum, err
	}
	if metadata := side.Resource.StaticContent; metadata != nil {
		d, err := validateDigest(metadata.Checksum.Type, metadata.Checksum.Value)
		return d, model.FileContentEvidenceStaticMetadata, err
	}
	if captured := side.Resource.CapturedContent; captured != nil {
		d, err := validateDigest(captured.Algorithm, captured.Digest)
		return d, model.FileContentEvidenceCaptured, err
	}
	if side.Context.Historical {
		return DigestEvidence{}, "", errHistoricalEvidence
	}
	refs, err := references(p["source"])
	if err != nil {
		return DigestEvidence{}, "", err
	}
	if retriever == nil {
		return DigestEvidence{}, "", errRetrieverUnavailable
	}
	if side.Context.Environment == "" {
		return DigestEvidence{}, "", errMissingEnvironment
	}
	rc := RetrievalContext{Certname: certname, Identity: side.Resource.Identity, Environment: side.Context.Environment}
	for _, ref := range refs {
		d, err := retriever.Digest(ctx, ref, rc)
		if errors.Is(err, ErrSourceNotFound) {
			continue
		}
		if err != nil {
			return DigestEvidence{}, "", err
		}
		d, err = validateDigest(d.Algorithm, d.Digest)
		return d, model.FileContentEvidenceCompilerRetrieval, err
	}
	return DigestEvidence{}, "", ErrSourceNotFound
}

func validateDigest(algorithm, value string) (DigestEvidence, error) {
	algorithm = strings.ToLower(algorithm)
	lengths := map[string]int{"md5": 32, "sha256": 64, "sha224": 56, "sha384": 96, "sha512": 128}
	n, ok := lengths[algorithm]
	if !ok {
		return DigestEvidence{}, errInvalidChecksum
	}
	if strings.HasPrefix(value, "{") {
		end := strings.IndexByte(value, '}')
		if end < 0 || strings.ToLower(value[1:end]) != algorithm {
			return DigestEvidence{}, errInvalidChecksum
		}
		value = value[end+1:]
	}
	if len(value) != n {
		return DigestEvidence{}, errInvalidChecksum
	}
	if _, err := hex.DecodeString(value); err != nil {
		return DigestEvidence{}, errInvalidChecksum
	}
	return DigestEvidence{Algorithm: algorithm, Digest: strings.ToLower(value)}, nil
}

func references(value any) ([]string, error) {
	switch v := value.(type) {
	case string:
		if v != "" {
			return []string{v}, nil
		}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok || s == "" {
				return nil, errNoContentOrSource
			}
			out = append(out, s)
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, errNoContentOrSource
}

func parameters(r model.Resource) map[string]any {
	out := make(map[string]any, len(r.Parameters))
	for k, v := range r.Parameters {
		for {
			m, ok := v.(map[string]any)
			if !ok || m["__ptype"] != "Sensitive" {
				break
			}
			v = m["__pvalue"]
		}
		out[k] = v
	}
	return out
}

func nonByteComparable(r model.Resource, p map[string]any) bool {
	if r.RecursiveContent || isDirectoryOrRecursive(p) {
		return true
	}
	if m := r.StaticContent; m != nil && m.Type != "file" {
		return true
	}
	return false
}

// managesContent reports whether the catalog asks Puppet to place bytes
// at this path at all. `ensure => absent` asks for the file to be gone
// and `ensure => link` asks for a symlink whose target parameter, not
// its content, is the desired state; Puppet ignores content, source and
// checksum_value in both cases. A resource that manages no bytes has
// nothing to compare, which is a determinate answer rather than missing
// evidence, so it must not be classified as an unsupported comparison.
func managesContent(p map[string]model.Value) bool {
	ensure, ok := getStringParam(p, "ensure")
	if !ok {
		return true
	}
	return !strings.EqualFold(ensure, "absent") && !strings.EqualFold(ensure, "link")
}

func isDirectoryOrRecursive(p map[string]model.Value) bool {
	if ensure, _ := getStringParam(p, "ensure"); strings.EqualFold(ensure, "directory") {
		return true
	}
	switch v := p["recurse"].(type) {
	case bool:
		return v
	case string:
		return v != "" && !strings.EqualFold(v, "false") && v != "0"
	case model.Number:
		return string(v) != "0"
	}
	return false
}

func getStringParam(p map[string]model.Value, key string) (string, bool) {
	s, ok := p[key].(string)
	return s, ok
}

func stateFromDigests(before, after string) model.FileContentState {
	if before == after {
		return model.FileContentUnchanged
	}
	return model.FileContentChanged
}

func hashLocalContent(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func verifyContentDiagnostic(severity model.DiagnosticSeverity, certname string, identity model.ResourceIdentity, reason string) model.Diagnostic {
	return model.Diagnostic{Severity: severity, Operation: model.OperationVerifyContent, Certname: certname, Message: identity.String() + ": " + reason}
}

var (
	ErrSourceNotFound     = errors.New("filecontent: source was not found")
	errHistoricalEvidence = errors.New("filecontent: historical content evidence is unavailable")
	errInvalidChecksum    = errors.New("filecontent: invalid checksum")
	ErrNonByteComparable  = errors.New("filecontent: directory, recursive or non-file byte comparison is unsupported")
	errMissingEnvironment = errors.New("filecontent: retrieval requires an environment")
)
