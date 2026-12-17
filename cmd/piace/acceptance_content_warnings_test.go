package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/example42/piace/internal/exitcode"
	"github.com/example42/piace/internal/model"
)

const suppressSourceWarnings = "file_content:\n  suppress_source_warnings: true\n"

func TestAcceptance_SuppressSourceContentWarnings(t *testing.T) {
	h := newHarness(t)
	baseline := []resourceSpec{
		{Type: "File", Title: "/same", Parameters: map[string]any{"source": "puppet:///modules/app/same"}},
		{Type: "File", Title: "/changed", Parameters: map[string]any{"source": "puppet:///modules/app/old"}},
		{Type: "File", Title: "/directory", Parameters: map[string]any{"source": "puppet:///modules/app/dir", "recurse": true}},
		{Type: "File", Title: "/local", Parameters: map[string]any{"source": "/local/file"}},
	}
	candidate := append([]resourceSpec(nil), baseline...)
	candidate[1].Parameters = map[string]any{"source": "puppet:///modules/app/new"}
	h.seedTarget("web-01.example.test", baseline, candidate, nil)
	h.compiler.fileContent["modules/app/same"] = "same bytes"
	h.compiler.fileContent["modules/app/new"] = "new bytes"
	targets := targetsYAML(defaultDefaults, target("web-01.example.test"))
	h.writeConfigs(t, targets)
	before := h.compare(t)
	h.writeConfigs(t, suppressSourceWarnings+targets)
	after := h.compare(t)
	if before.code != exitcode.Success || after.code != before.code {
		t.Fatalf("exits = %d/%d, stderr: %s / %s", before.code, after.code, before.stderr, after.stderr)
	}
	for format, artifact := range after.all() {
		if strings.Contains(artifact, "verify_content") {
			t.Errorf("%s still carries source warnings", format)
		}
	}
	for format, artifact := range before.all() {
		if !strings.Contains(artifact, "verify_content") {
			t.Errorf("%s default warnings absent", format)
		}
	}
	var original, quiet model.Result
	if err := json.Unmarshal([]byte(before.json), &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(after.json), &quiet); err != nil {
		t.Fatal(err)
	}
	if len(original.Targets[0].Diagnostics) != 4 || len(quiet.Targets[0].Diagnostics) != 0 {
		t.Fatalf("diagnostic counts = %d/%d", len(original.Targets[0].Diagnostics), len(quiet.Targets[0].Diagnostics))
	}
	if !reflect.DeepEqual(original.Targets[0].NodeDiff, quiet.Targets[0].NodeDiff) || !reflect.DeepEqual(original.Aggregate, quiet.Aggregate) || original.Outcome != quiet.Outcome {
		t.Fatal("suppression changed comparison evidence or outcome")
	}
	changes := quiet.Targets[0].NodeDiff.ResourceChanges
	if len(changes) != 1 || changes[0].FileContent == nil || changes[0].FileContent.State != model.FileContentReferenceChanged {
		t.Fatalf("source-reference difference disappeared: %+v", changes)
	}
}

func TestAcceptance_SuppressSourceWarningsPreservesErrors(t *testing.T) {
	h := newHarness(t)
	resources := []resourceSpec{{Type: "File", Title: "/missing", Parameters: map[string]any{"source": "puppet:///modules/app/missing"}}}
	h.seedTarget("web-01.example.test", resources, resources, nil)
	h.writeConfigs(t, suppressSourceWarnings+targetsYAML(defaultDefaults, target("web-01.example.test")))
	got := h.compare(t)
	if got.code != exitcode.OperationalError {
		t.Fatalf("retrieval failure was silenced: exit %d, stderr: %s", got.code, got.stderr)
	}
	for format, artifact := range got.all() {
		if !strings.Contains(artifact, "verify_content") {
			t.Errorf("%s lost the retrieval error", format)
		}
	}
}

const listUnverified = "notices:\n  list_unverified: true\n"

// The notice lists what a suppression hid, once for the run, in every format,
// without being a warning and without changing a single outcome.
func TestAcceptance_ListUnverifiedNotice(t *testing.T) {
	h := newHarness(t)
	baseline := []resourceSpec{
		{Type: "File", Title: "/same", Parameters: map[string]any{"source": "puppet:///modules/app/same"}},
		{Type: "File", Title: "/directory", Parameters: map[string]any{"source": "puppet:///modules/app/dir", "recurse": true}},
	}
	h.seedTarget("web-01.example.test", baseline, baseline, nil)
	h.seedTarget("web-02.example.test", baseline, baseline, nil)
	h.compiler.fileContent["modules/app/same"] = "same bytes"
	targets := targetsYAML(defaultDefaults, target("web-01.example.test"), target("web-02.example.test"))

	h.writeConfigs(t, suppressSourceWarnings+targets)
	quiet := h.compare(t)
	h.writeConfigs(t, suppressSourceWarnings+listUnverified+targets)
	listed := h.compare(t)

	if quiet.code != listed.code || listed.code != exitcode.Success {
		t.Fatalf("exits = %d/%d, stderr: %s / %s", quiet.code, listed.code, quiet.stderr, listed.stderr)
	}
	for format, artifact := range quiet.all() {
		if strings.Contains(artifact, "Not verified") || strings.Contains(artifact, `"unverified"`) {
			t.Errorf("%s carries the notice without asking for it", format)
		}
	}
	for format, artifact := range listed.all() {
		wants := []string{"/same", "/directory"}
		if format == "json" {
			wants = append(wants, `"unverified"`)
		} else {
			wants = append(wants, "Not verified (warnings suppressed by configuration)")
		}
		for _, want := range wants {
			if !strings.Contains(artifact, want) {
				t.Errorf("%s lacks %q", format, want)
			}
		}
		if strings.Contains(artifact, "verify_content") || strings.Contains(artifact, "WARNING") {
			t.Errorf("%s presents the notice as a warning", format)
		}
	}

	var original, result model.Result
	if err := json.Unmarshal([]byte(quiet.json), &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(listed.json), &result); err != nil {
		t.Fatal(err)
	}
	want := []model.UnverifiedItem{
		{Identity: model.ResourceIdentity{Type: "File", Title: "/directory"}, Parameter: "content", Reason: model.UnverifiedSourceContent, Nodes: 2},
		{Identity: model.ResourceIdentity{Type: "File", Title: "/same"}, Parameter: "content", Reason: model.UnverifiedSourceContent, Nodes: 2},
	}
	if !reflect.DeepEqual(result.Unverified, want) {
		t.Fatalf("unverified = %+v", result.Unverified)
	}
	if len(result.Diagnostics) != 0 || result.Outcome != original.Outcome || !reflect.DeepEqual(result.Aggregate, original.Aggregate) || !reflect.DeepEqual(result.Targets, original.Targets) {
		t.Fatal("the notice changed a diagnostic, an outcome or a comparison")
	}
}
