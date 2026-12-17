package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/example42/piace/internal/exitcode"
)

func TestAcceptance_CompareProtectsTLSInputs(t *testing.T) {
	h := newHarness(t)
	h.writeConfigs(t, targetsYAML(defaultDefaults, target("web-01.example.test")))
	got := h.compare(t, "--json-out", h.fixture.privateKey)
	if got.code != exitcode.OperationalError || !strings.Contains(got.stderr, "would overwrite") || h.pdb.count() != 0 {
		t.Fatalf("exit %d, requests %d, stderr %s", got.code, h.pdb.count(), got.stderr)
	}
}

func TestAcceptance_ExplainChecksInputsBeforeInference(t *testing.T) {
	h := newHarness(t)
	h.writeConfigs(t, targetsYAML(defaultDefaults, target("web-01.example.test")))
	h.seedTarget("web-01.example.test", baseResources(), changedResources(), baseEdges())
	report := h.storedReport(t)
	for _, name := range []string{"change.yaml", "token", "policy"} {
		t.Run(name, func(t *testing.T) {
			stub := newInferenceStub(t)
			services := h.path("files.yaml")
			writeFixtureFile(t, services, []byte(fmt.Sprintf(`version: 1
inference:
  endpoint: %s
  model: test
  token_file: token
  policy_notes_file: policy
`, stub.server.URL)))
			writeFixtureFile(t, h.path("change.yaml"), []byte("version: 1\nchange: {title: test}\n"))
			writeFixtureFile(t, h.path("token"), []byte("test-token"))
			writeFixtureFile(t, h.path("policy"), []byte("test notes"))
			got := h.explain(t, stub, report, "--services", services, "--change", h.path("change.yaml"), "--ai-out", h.path(name))
			if got.code != exitcode.OperationalError || !strings.Contains(got.stderr, "would overwrite") || stub.count() != 0 {
				t.Fatalf("exit %d, requests %d, stderr %s", got.code, stub.count(), got.stderr)
			}
		})
	}
	t.Run("invalid junit configuration", func(t *testing.T) {
		stub := newInferenceStub(t)
		path := h.path("bad.yaml")
		writeFixtureFile(t, path, []byte("version: 1\njunit: {typo: true}\n"))
		got := h.explain(t, stub, report, "--targets", path, "--junit-out", h.path("out.xml"))
		if got.code != exitcode.OperationalError || stub.count() != 0 {
			t.Fatalf("exit %d, requests %d, stderr %s", got.code, stub.count(), got.stderr)
		}
	})
}
