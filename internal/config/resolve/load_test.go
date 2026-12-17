package resolve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example42/piace/internal/config"
)

const validTargetsYAML = `
version: 1
defaults:
  candidate:
    environment: feature-123
    catalog_api: v4
  facts:
    source: puppetdb
  baseline:
    source: file
    environment: production
    file: snapshots/catalogs/{certname}.json
  fail_on_diff: true
targets:
  - certname: web-01.example.test
`

const validServicesYAML = `
version: 1
compiler:
  endpoint: https://compiler.example.test:8140
  ca_bundle: compiler-ca.pem
  client_cert: compiler-client.pem
  private_key: compiler-client.key
puppetdb:
  endpoint: https://puppetdb.example.test:8081
  ca_bundle: puppetdb-ca.pem
  client_cert: puppetdb-client.pem
  private_key: puppetdb-client.key
`

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%s): %v", p, err)
	}
	return p
}

func TestLoad_ValidFilesResolveTargetsRelativeToTargetFileDir(t *testing.T) {
	dir := t.TempDir()
	targetsPath := writeTempFile(t, dir, "targets.yaml", validTargetsYAML)
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)

	cfg, err := Load(CommandCompare, targetsPath, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Targets) != 1 {
		t.Fatalf("len(Targets) = %d, want 1", len(cfg.Targets))
	}
	wantFile := filepath.Join(dir, "snapshots/catalogs/web-01.example.test.json")
	if cfg.Targets[0].Baseline.File != wantFile {
		t.Errorf("Baseline.File = %q, want %q", cfg.Targets[0].Baseline.File, wantFile)
	}
	if cfg.Services.Compiler.URL == nil {
		t.Errorf("Services.Compiler.URL is nil")
	}
}

func TestLoad_AccumulatesErrorsFromBothFiles(t *testing.T) {
	dir := t.TempDir()
	invalidTargets := `
version: 1
targets:
  - certname: ""
`
	invalidServices := `
version: 1
compiler:
  endpoint: http://insecure.example.test
  ca_bundle: ca.pem
  client_cert: client.pem
  private_key: client.key
puppetdb:
  endpoint: https://puppetdb.example.test:8081
  ca_bundle: ca.pem
  client_cert: client.pem
  private_key: client.key
`
	targetsPath := writeTempFile(t, dir, "targets.yaml", invalidTargets)
	servicesPath := writeTempFile(t, dir, "services.yaml", invalidServices)

	_, err := Load(CommandCompare, targetsPath, servicesPath, Overrides{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("error type = %T, want *ValidationError", err)
	}
	if len(ve.Problems()) < 2 {
		t.Errorf("Problems() = %v, want problems from both files", ve.Problems())
	}
}

func TestLoad_MissingFileIsError(t *testing.T) {
	dir := t.TempDir()
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)
	_, err := Load(CommandCompare, filepath.Join(dir, "does-not-exist.yaml"), servicesPath, Overrides{})
	if err == nil {
		t.Fatal("expected error for missing target file, got nil")
	}
}

func TestLoad_JUnitSection(t *testing.T) {
	dir := t.TempDir()
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)

	plain := writeTempFile(t, dir, "plain.yaml", validTargetsYAML)
	cfg, err := Load(CommandCompare, plain, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JUnit != (config.JUnitConfig{}) {
		t.Errorf("JUnit = %+v, want the zero value when the section is absent", cfg.JUnit)
	}

	section := "junit:\n  details_as_error: true\n  impact_estimate: true\n  change_assessment: true\n"
	withSection := writeTempFile(t, dir, "junit.yaml", section+validTargetsYAML)
	cfg, err = Load(CommandCompare, withSection, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := config.JUnitConfig{DetailsAsError: true, ImpactEstimate: true, ChangeAssessment: true}
	if cfg.JUnit != want {
		t.Errorf("JUnit = %+v, want %+v", cfg.JUnit, want)
	}
	got, err := LoadJUnitConfig(withSection)
	if err != nil || got != want {
		t.Errorf("LoadJUnitConfig = %+v, %v", got, err)
	}

	typo := writeTempFile(t, dir, "typo.yaml", "junit:\n  details_as_eror: true\n"+validTargetsYAML)
	if _, err := LoadJUnitConfig(typo); err == nil {
		t.Error("an unknown junit key was accepted")
	}
}

func TestLoad_SensitiveSection(t *testing.T) {
	dir := t.TempDir()
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)

	plain := writeTempFile(t, dir, "plain.yaml", validTargetsYAML)
	cfg, err := Load(CommandCompare, plain, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sensitive.AbsentFromBaseline != "" {
		t.Errorf("policy set without the section: %q", cfg.Sensitive.AbsentFromBaseline)
	}

	for _, want := range []config.AbsentFromBaselinePolicy{config.AbsentFromBaselineReport, config.AbsentFromBaselineWarn, config.AbsentFromBaselineIgnore} {
		path := writeTempFile(t, dir, "ok-"+string(want)+".yaml", "sensitive:\n  absent_from_baseline: "+string(want)+"\n"+validTargetsYAML)
		cfg, err := Load(CommandCompare, path, servicesPath, Overrides{})
		if err != nil {
			t.Fatalf("Load %s: %v", want, err)
		}
		if cfg.Sensitive.AbsentFromBaseline != want {
			t.Errorf("absent_from_baseline = %q, want %q", cfg.Sensitive.AbsentFromBaseline, want)
		}
	}

	for name, body := range map[string]string{
		"bad value":   "sensitive:\n  absent_from_baseline: skip\n",
		"unknown key": "sensitive:\n  absent_from_baselines: warn\n",
	} {
		path := writeTempFile(t, dir, strings.ReplaceAll(name, " ", "-")+".yaml", body+validTargetsYAML)
		if _, err := Load(CommandCompare, path, servicesPath, Overrides{}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLoad_NoticesSection(t *testing.T) {
	dir := t.TempDir()
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)

	plain := writeTempFile(t, dir, "plain.yaml", validTargetsYAML)
	cfg, err := Load(CommandCompare, plain, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Notices.ListUnverified {
		t.Error("list_unverified on without the section")
	}

	on := writeTempFile(t, dir, "on.yaml", "notices:\n  list_unverified: true\n"+validTargetsYAML)
	cfg, err = Load(CommandCompare, on, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Notices.ListUnverified {
		t.Error("list_unverified not loaded")
	}

	typo := writeTempFile(t, dir, "typo.yaml", "notices:\n  list_unverifed: true\n"+validTargetsYAML)
	if _, err := Load(CommandCompare, typo, servicesPath, Overrides{}); err == nil {
		t.Error("an unknown notices key was accepted")
	}
}

func TestLoad_FileContentSection(t *testing.T) {
	dir := t.TempDir()
	servicesPath := writeTempFile(t, dir, "services.yaml", validServicesYAML)

	plain := writeTempFile(t, dir, "plain.yaml", validTargetsYAML)
	cfg, err := Load(CommandCompare, plain, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.FileContent.SuppressSourceWarnings {
		t.Error("source warnings suppressed without the section")
	}

	on := writeTempFile(t, dir, "on.yaml", "file_content:\n  suppress_source_warnings: true\n"+validTargetsYAML)
	cfg, err = Load(CommandCompare, on, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.FileContent.SuppressSourceWarnings {
		t.Error("suppress_source_warnings not loaded")
	}

	historical := writeTempFile(t, dir, "historical.yaml", "file_content:\n  suppress_historical_warnings: true\n"+validTargetsYAML)
	cfg, err = Load(CommandCompare, historical, servicesPath, Overrides{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.FileContent.SuppressHistoricalWarnings || cfg.FileContent.SuppressSourceWarnings {
		t.Error("suppress_historical_warnings not loaded independently")
	}

	typo := writeTempFile(t, dir, "typo.yaml", "file_content:\n  suppress_source_warning: true\n"+validTargetsYAML)
	if _, err := Load(CommandCompare, typo, servicesPath, Overrides{}); err == nil {
		t.Error("an unknown file_content key was accepted")
	}
}
