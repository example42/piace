// Package report renders the shared result document (model.Result) into
// four output formats: concise CI text, versioned canonical JSON,
// self-contained HTML, and JUnit XML for CI test results.
//
// # One projection, four formats
//
// HTML, text, JSON, and JUnit derive from the same redacted projection, which
// prevents format drift and secret exposure. That projection is
// model.Result itself. Redaction has already happened upstream, inside
// internal/diff's pass 3, strictly before serialization, and the
// unredacted evidence never leaves that package:
// model.ResourceChange.Fingerprint is `json:"-"` and the raw canonical
// values are gone by the time a Result exists. No renderer in this
// package can therefore disclose a sensitive value, because none of them
// has access to one. Renderers use the classified target outcomes rather
// than deciding whether a difference is allowed themselves. JUnit also
// reduces run diagnostics alone for its separate diagnostic case.
//
// The shared formatting helpers in render.go exist for the same reason.
// A value rendered one way in text and another way in HTML is format
// drift even when both are safe, so both formats call formatValue, and
// both label the same sections with the same constants.
//
// # Reading a document back
//
// DecodeJSON is the inverse of JSON, and it is where a stored document
// stops being a file and starts being evidence. Decoding is bounded and
// strict, and what decodes is then checked by Validate for the things a
// schema cannot express: that the outcome is what the document's own
// targets reduce to, that every aggregate group refers to a change that
// exists and is of its kind, that a failed target actually records its
// failure, and that no published value carries a Sensitive wrapper or a
// File content-bearing parameter's value.
//
// That last check is the reason the rest are not merely tidiness. This
// package cannot disclose a secret it never received, but `explain`
// transmits a stored document to an inference service, and a document
// arriving from disk has not been through internal/diff's redaction. A
// forged wrapper would otherwise be disclosed on the strength of having
// been in a file. Redaction markers are not omissions and stay readable:
// a redacted entry is present, marked, and carries no digest.
//
// # Report detail
//
// The formats show the same document at different levels of detail.
// This is display policy, not a second projection: renderers do not
// recompute what a comparison found, and every format decides through
// the same shared helpers (formatValue, changeSummary/changeParts,
// estimateCount, targetCountList), so they cannot drift apart in what a
// value says.
//
//   - JSON is the complete record and takes no options at all.
//   - HTML is complete too, and uses disclosure rather than omission:
//     resource changes, edge changes, aggregate groups, an estimate's PQL,
//     request options and full certname list are all on the page, inside
//     closed <details>. Every list of rows is closed and every summary
//     carries the count of what it holds, so the page a reader lands on is
//     an index of the run: the outcome, the reasons, the tally, and one
//     line per target with a counted chip per section, and one click
//     reaches any of it. Nothing is capped, because a closed disclosure
//     already keeps a thousand certnames out of the reading path without
//     reaches any of it. Nothing is capped, because a closed disclosure
//     already keeps a thousand certnames out of the reading path without
//     dropping a name. Warning-severity target diagnostics (verify_content
//     and similar) use the same counted-chip pattern. content_indeterminate
//     File parameter rows are omitted from Resource changes because the
//     differ no longer emits them as differences (verify_content notices
//     carry the unverified comparison); the filter also covers older
//     stored documents that still contain such rows. What stays outside
//     every disclosure is everything that has to be visibly marked
//     (see below), plus the estimate label and note.
//   - JUnit maps each target to a test case, with a separate case for run
//     diagnostics. Allowed differences pass, policy differences fail,
//     and compilation or operational failures are errors. Case output uses
//     the text helpers and adds edge changes. Suite output summarizes the
//     run, aggregate resource changes, and labelled impact estimates with
//     all returned certnames, omitting PQL and request options. JUnitOptions
//     (from the targets file's junit section) can additionally repeat each
//     passing case's evidence as an error message, for consumers that hide
//     system-out, and add one case each for the impact estimates and the
//     change assessment; the zero value is the report described above.
//   - Text omits detail because a CI log is a linear
//     read with no way to skip a section and no way to expand one. It
//     drops edge changes (a run's edge differences routinely outnumber
//     its resource differences and are usually connected to them), an
//     estimate's PQL and request options (identical in shape on every
//     line of a section that can run to hundreds of entries), and an
//     estimate's certnames past Options.inlineCertnameCap unless
//     Options.ImpactNodes is set. The count is never elided, only names.
//
// # The change assessment is a fourth thing, and it is not part of that
//
// HTML and Text take a second input `piace explain` supplies and `piace
// compare` never does: an advisory change assessment (internal/assess).
// It is a parameter rather than a field of a model.Result on purpose,
// keeping it out of the result document, and a nil one renders nothing at all, not an empty
// section and not a stray newline, so a report rendered without one is
// byte-identical to what v0.1.0 produced. That identity is asserted
// against a checked-in golden captured before the parameter existed.
//
// Where the deterministic sections above it are a record, the assessment
// is an opinion, so the page marks it as one: AssessmentNote states in
// both formats that it is advisory, model-generated and not
// deterministic, and the section renders below every deterministic
// section, never above one. What stays outside the section's disclosure
// is the run risk indication and everything that qualifies it, meaning
// the model id, a truncated selection, a partial input, and the
// assessment's own diagnostics, for the same reason the outcome badges
// do: an assessment reading "unknown" with its reason folded away is a
// page that looks broken rather than one that failed.
//
// Text carries the run risk indication and review focus and stops there.
// Per-group rationale is model prose, one paragraph per group, and a CI
// log has no way to skip a section; it is in HTML and in the JSON
// artifact, both of which a reader can navigate. Nothing in an
// assessment is ever wrapped in template.HTML: it is text a remote
// service wrote, and it is untrusted in exactly the way a resource title
// from a catalog is.
//
// So edges identified and retained through aggregation as a distinct
// kind, suppressed-difference counts, complete node diffs, and the exact
// generated PQL query are discharged by the JSON report and, for
// everything but the JSON envelope itself, visibly by the HTML report as
// well. The HTML artifact also embeds the canonical JSON in its closing
// disclosure, so the page is a complete record twice over.
//
// One consequence has to be handled explicitly rather than by omission.
// model.NodeDiff.HasDifference is true for a target whose only
// differences are edges, and that target still drives the run's outcome
// and exit code. HTML renders those edges, so nothing is needed there;
// the text report prints a note instead of an empty change list, because
// a report that showed nothing would read as "no changes" on a run that
// exits non-zero, contradicting its own stated outcome. The same applies
// to content_indeterminate File parameter rows: the differ no longer
// emits them as differences (Notices name those resources instead), and
// text/HTML also filter them from older stored documents that still
// carry such rows so a report never presents unverified content as a
// verified delta. For the same reason every section header in both
// formats counts what it actually displays rather than what the
// document holds.
//
// # A light page, and nothing to fetch
//
// "No HTTP server, a CDN, network access, or sibling assets" is stronger
// than it first reads: it also rules out a webfont and an image file.
// The HTML report is therefore built from system font stacks with
// declared fallbacks, and its only piece of iconography, the disclosure
// triangle, is drawn with CSS borders rather than set in a glyph a
// reader's machine may not have. The page commits to a single light
// palette rather than following the reader's system theme: a review
// artifact gets shared, printed, and pasted into tickets, and one
// appearance is one thing to check.
//
// # The impact-estimate label
//
// The result has to be labelled a **Potential impact estimate**, and
// must never state that selected nodes will change. internal/impact
// deliberately emits no such wording, since model.ImpactEstimate carries
// state rather than prose, so the obligation is discharged here, in
// every format, via ImpactEstimateLabel and ImpactEstimateNote. Both are
// package constants rather than per-format literals so the formats
// cannot drift into saying different things, and neither ever describes
// a returned certname as a node that will change: the estimate says only
// that a node's latest stored catalog contains the resource.
//
// The compact per-estimate line depends on that section header for its
// meaning. "Class[Foo]: 9 nodes: ..." is not a claim about those nodes on
// its own, because ImpactEstimateNote stands immediately above it and
// says, once for the whole section, what a listed certname does and does
// not mean. Any format that ever prints an estimate line without that
// header would be stating exactly what an estimate must never claim.
//
// # HTML safety
//
// The artifact has to open over `file://` without an HTTP server, a CDN,
// network access, or sibling assets, and external HTML assets and
// user-controlled template execution are both excluded. The template
// here is a package constant with inlined CSS and no JavaScript at all:
// expand and collapse use <details>, which needs none, so there is no
// script context in the document and no script-context escaping to get
// wrong.
//
// Every value the page shows, resource titles, parameter values,
// diagnostic messages and PQL text alike, originates in Puppet code or a
// service response and is untrusted. All of it is interpolated through
// html/template, whose contextual escaping is the mechanism that makes a
// title containing `</script>` or `<img onerror=...>` inert. No renderer
// here concatenates HTML by hand.
//
// # Text safety
//
// The same values are untrusted in a terminal, where the threat is not
// markup but the ANSI control sequences a CI log viewer executes: an ESC
// in a resource title followed by a forged outcome line makes a run that
// exits 30 read as clean to whoever is deciding whether to merge it.
// Every line of the text report goes through textf (text.go), which
// replaces C0, DEL and C1 in each interpolated value with a printable
// escape and preserves only the newlines the format string itself
// contributes. JSON needs no equivalent, since JSON escaping already
// makes a control character inert and that document's canonical checksum
// is what `explain` ties an assessment to.
package report

// ImpactEstimateLabel is the exact visible label the impact-estimate
// section carries in every output format.
const ImpactEstimateLabel = "Potential impact estimate"

// ImpactEstimateNote is the fixed explanatory sentence shown beside
// ImpactEstimateLabel in every format. It states what the estimate does
// and does not claim and uses CONTEXT.md's terminology (never "affected
// nodes" or "blast radius").
const ImpactEstimateNote = "Reports only that a node's latest stored catalog contains this exact resource type and title. It does not state that the node will change, and PIACE does not compile these nodes."

// UnverifiedLabel is the visible heading of the run-level list of resource
// parameters PIACE could not verify and whose warnings a suppression option
// hid. It is shown only when the targets file asks for it
// (`notices.list_unverified`).
const UnverifiedLabel = "Not verified (warnings suppressed by configuration)"

// UnverifiedNote is the fixed sentence shown beside UnverifiedLabel in every
// format. The section is a notice, not a finding: it must not read as a
// warning, and it must not read as evidence that nothing changed either.
const UnverifiedNote = "PIACE could not verify these resource parameters, and the targets file suppresses the warnings for them. This is a notice: it does not change the outcome or the exit code, and the absence of a reported difference for them does not mean they are unchanged."

// AssessmentLabel is the visible heading of the change-assessment
// section. The section is named for what it is, an assessment of a
// change, and never for the outcome of the comparison, which the
// deterministic sections above it already state.
const AssessmentLabel = "Change assessment"

// AssessmentNote is the fixed sentence shown beside AssessmentLabel in
// every format that carries an assessment. Like ImpactEstimateNote it is
// a package constant rather than per-format prose, so no format can
// quietly describe a change assessment as something firmer than it is.
//
// It states the three things a reader has to know before reading a word
// of what a model said: that this is advisory, that it is generated, and
// that running the same command again may say something different. What
// it is not is a disclaimer for the section's benefit. A risk indication
// is an opinion about a change, and a page that presents it beside a
// deterministic outcome without saying which is which is misleading
// whatever the model got right.
//
// Resource and edge groups share the assessment budget; the artifact records
// the total, assessed count and whether any groups were omitted.
const AssessmentNote = "Advisory and model-generated: not deterministic, not part of the result document, and never able to affect the outcome or exit code above. Two runs over the same report may say different things. Resource and dependency-graph edge groups share the assessment limit; omitted groups are recorded as truncation."
