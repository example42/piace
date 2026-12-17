// Package config defines the versioned schema types for PIACE's target
// file and service configuration files.
//
// This package defines shape only: decoding (including unknown-field
// rejection), default resolution, path/glob validation, and cross-field
// validation are implemented separately (, "Target configuration
// resolution"). Keeping the schema and the resolver in separate concerns
// lets later work build a resolved model on top of this stable wire
// shape without churning the wire shape itself.
package config

// TargetFileVersion is the only supported `version` value for a target
// file. A future incompatible schema change would introduce a new integer
// value and an explicit migration path, not silent reinterpretation.
const TargetFileVersion = 1

// TargetFile is the root document of a `--targets` YAML file.
type TargetFile struct {
	Version  int      `json:"version" yaml:"version"`
	Defaults Defaults `json:"defaults" yaml:"defaults"`
	// JUnit is run-level report policy, not a per-target setting, so it
	// sits beside defaults rather than inside it.
	JUnit JUnitConfig `json:"junit,omitempty" yaml:"junit,omitempty"`
	// FileContent is run-level File content policy; like JUnit it applies
	// to the whole run, not to a target.
	FileContent FileContentConfig `json:"file_content,omitempty" yaml:"file_content,omitempty"`
	// Sensitive is run-level policy for sensitive parameters a PuppetDB
	// baseline cannot hold.
	Sensitive SensitiveConfig `json:"sensitive,omitempty" yaml:"sensitive,omitempty"`
	// Notices selects informational sections added to the report. They never
	// change an outcome or an exit code.
	Notices NoticesConfig `json:"notices,omitempty" yaml:"notices,omitempty"`
	Targets []Target      `json:"targets" yaml:"targets"`
}

// NoticesConfig selects informational report sections. Every key defaults to
// false, which is the default report.
type NoticesConfig struct {
	// ListUnverified adds one run-level list of the resource parameters PIACE
	// could not verify and whose warnings a suppression option hid
	// (file_content.suppress_source_warnings, file_content.suppress_historical_warnings
	// and sensitive.absent_from_baseline: ignore). It is a notice, not a
	// warning, and it is deduplicated across the run rather than per node.
	ListUnverified bool `json:"list_unverified,omitempty" yaml:"list_unverified,omitempty"`
}

// AbsentFromBaselinePolicy selects how a parameter the candidate marks
// sensitive, and a PuppetDB baseline lacks, is reported. Puppet's PuppetDB
// terminus deletes sensitive parameters before storing a catalog, so such a
// parameter's absence is not evidence that it changed.
type AbsentFromBaselinePolicy string

const (
	// AbsentFromBaselineReport reports the parameter as a difference. It is
	// the default, and is also the empty value.
	AbsentFromBaselineReport AbsentFromBaselinePolicy = "report"
	// AbsentFromBaselineWarn does not report a difference and records one
	// warning naming the resource and parameter.
	AbsentFromBaselineWarn AbsentFromBaselinePolicy = "warn"
	// AbsentFromBaselineIgnore neither reports a difference nor warns.
	AbsentFromBaselineIgnore AbsentFromBaselinePolicy = "ignore"
)

// SensitiveConfig selects how sensitive parameters are compared against a
// PuppetDB baseline. Its zero value is the default report.
type SensitiveConfig struct {
	// AbsentFromBaseline applies only when the baseline came from PuppetDB
	// and the candidate marks the parameter sensitive. A new sensitive
	// parameter looks exactly like a stripped one there, so warn and ignore
	// can hide a real addition; report cannot.
	AbsentFromBaseline AbsentFromBaselinePolicy `json:"absent_from_baseline,omitempty" yaml:"absent_from_baseline,omitempty"`
}

// FileContentConfig selects how File content notices are reported. Every
// key defaults to false, which is the default report.
type FileContentConfig struct {
	// SuppressSourceWarnings silences the verify_content warnings for File
	// resources with a `source` parameter whose bytes cannot be compared
	// (historical digests missing, recursive or directory sources, sources
	// the compiler cannot serve). It applies to every report format and
	// leaves comparison evidence, source-reference differences, errors and
	// warnings for resources without a source untouched.
	SuppressSourceWarnings bool `json:"suppress_source_warnings,omitempty" yaml:"suppress_source_warnings,omitempty"`
	// SuppressHistoricalWarnings silences the verify_content warning that a
	// historical (baseline) catalog retains no content digest, for any File
	// resource, with or without a `source`. Other warnings and every error
	// are untouched.
	SuppressHistoricalWarnings bool `json:"suppress_historical_warnings,omitempty" yaml:"suppress_historical_warnings,omitempty"`
}

// JUnitConfig selects what the JUnit report (`compare --junit-out`,
// `explain --junit-out`) carries beyond its default. Every key defaults to
// false, which is the default report.
type JUnitConfig struct {
	// DetailsAsError writes each case's evidence as an error element's
	// message as well, for consumers such as Azure Pipelines that do not
	// display system-out. They then show cases with differences as errored.
	DetailsAsError bool `json:"details_as_error,omitempty" yaml:"details_as_error,omitempty"`
	// ImpactEstimate adds a case holding the impact estimates.
	ImpactEstimate bool `json:"impact_estimate,omitempty" yaml:"impact_estimate,omitempty"`
	// ChangeAssessment adds a case holding the change assessment. Only
	// `explain` has one.
	ChangeAssessment bool `json:"change_assessment,omitempty" yaml:"change_assessment,omitempty"`
}

// Defaults holds the global defaults merged into every target before
// its own overrides are applied.
type Defaults struct {
	Candidate      CandidateConfig      `json:"candidate,omitempty" yaml:"candidate,omitempty"`
	Facts          FactsConfig          `json:"facts,omitempty" yaml:"facts,omitempty"`
	Baseline       BaselineConfig       `json:"baseline,omitempty" yaml:"baseline,omitempty"`
	Exclude        []ExclusionRule      `json:"exclude,omitempty" yaml:"exclude,omitempty"`
	Redact         []RedactionSelector  `json:"redact,omitempty" yaml:"redact,omitempty"`
	ImpactEstimate ImpactEstimateConfig `json:"impact_estimate,omitempty" yaml:"impact_estimate,omitempty"`
	FailOnDiff     *bool                `json:"fail_on_diff,omitempty" yaml:"fail_on_diff,omitempty"`
}

// Target is one per-target entry. Any field left zero-valued/nil is
// resolved from Defaults; certname is the only field a target must always
// supply itself.
type Target struct {
	Certname       string                `json:"certname" yaml:"certname"`
	Candidate      *CandidateConfig      `json:"candidate,omitempty" yaml:"candidate,omitempty"`
	Facts          *FactsConfig          `json:"facts,omitempty" yaml:"facts,omitempty"`
	Baseline       *BaselineConfig       `json:"baseline,omitempty" yaml:"baseline,omitempty"`
	Exclude        []ExclusionRule       `json:"exclude,omitempty" yaml:"exclude,omitempty"`
	Redact         []RedactionSelector   `json:"redact,omitempty" yaml:"redact,omitempty"`
	ImpactEstimate *ImpactEstimateConfig `json:"impact_estimate,omitempty" yaml:"impact_estimate,omitempty"`
	FailOnDiff     *bool                 `json:"fail_on_diff,omitempty" yaml:"fail_on_diff,omitempty"`
}

// CatalogAPI is the compiler catalog API version selected for candidate
// compilation.
type CatalogAPI string

const (
	CatalogAPIv3 CatalogAPI = "v3"
	CatalogAPIv4 CatalogAPI = "v4"
)

// CandidateConfig configures candidate catalog compilation.
type CandidateConfig struct {
	Environment string     `json:"environment,omitempty" yaml:"environment,omitempty"`
	CatalogAPI  CatalogAPI `json:"catalog_api,omitempty" yaml:"catalog_api,omitempty"`
	// AllowV3Fallback is only meaningful when CatalogAPI is v4. It defaults
	// to false and must be explicitly enabled;
	AllowV3Fallback *bool `json:"allow_v3_fallback,omitempty" yaml:"allow_v3_fallback,omitempty"`
	// TrustedFactsCompilerLookup is only meaningful when CatalogAPI is v4.
	// It asserts an operator-confirmed fact PIACE cannot itself observe:
	// that the configured compiler is set up to obtain a target's trusted
	// facts from PuppetDB when a v4 request omits the `trusted_facts` field.
	// PIACE uses the documented v4 omitted-field behavior only when that is
	// true, and the field defaults to false, so PIACE never assumes the
	// compiler-side configuration exists.
	TrustedFactsCompilerLookup *bool `json:"trusted_facts_compiler_lookup,omitempty" yaml:"trusted_facts_compiler_lookup,omitempty"`
}

// FactSourceKind selects where a target's factset is loaded from.
type FactSourceKind string

const (
	FactSourcePuppetDB FactSourceKind = "puppetdb"
	FactSourceFile     FactSourceKind = "file"
)

// FactsConfig configures the fact source used to compile a candidate.
type FactsConfig struct {
	Source FactSourceKind `json:"source,omitempty" yaml:"source,omitempty"`
	File   string         `json:"file,omitempty" yaml:"file,omitempty"`
}

// BaselineSourceKind selects where a target's baseline catalog is loaded
// from.
type BaselineSourceKind string

const (
	BaselineSourcePuppetDB BaselineSourceKind = "puppetdb"
	BaselineSourceFile     BaselineSourceKind = "file"
)

// BaselineConfig configures the baseline catalog source and its expected
// environment. A PuppetDB baseline whose returned
// environment differs from Environment to fail the target before diffing.
type BaselineConfig struct {
	Source      BaselineSourceKind `json:"source,omitempty" yaml:"source,omitempty"`
	Environment string             `json:"environment,omitempty" yaml:"environment,omitempty"`
	File        string             `json:"file,omitempty" yaml:"file,omitempty"`
}

// ExclusionRule suppresses matching resource (and connected edge)
// differences from the displayed and evaluated result. Type is an exact,
// case-sensitive Puppet resource type; Title is a case-sensitive
// `path.Match` glob pattern.
type ExclusionRule struct {
	Type  string `json:"type" yaml:"type"`
	Title string `json:"title" yaml:"title"`
}

// RedactionSelector replaces every matching parameter value with a
// stable redaction marker in all output formats. Both fields are exact,
// case-sensitive names.
type RedactionSelector struct {
	Type      string `json:"type" yaml:"type"`
	Parameter string `json:"parameter" yaml:"parameter"`
}

// ImpactEstimateConfig configures the optional PuppetDB-backed
// stored-catalog footprint estimate.
type ImpactEstimateConfig struct {
	Enabled *bool `json:"enabled,omitempty" yaml:"enabled,omitempty"`
	// Timeout is a Go duration string (e.g. "10s"), resolved and bounded by
	// the resolver, not this schema type.
	Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	// ResultLimit bounds the number of certnames retained in an impact
	// estimate sample; the adapter requests ResultLimit+1 to detect
	// truncation.
	ResultLimit *int `json:"result_limit,omitempty" yaml:"result_limit,omitempty"`
}
