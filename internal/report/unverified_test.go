package report

import (
	"strings"
	"testing"

	"github.com/example42/piace/internal/model"
)

func withUnverified(r model.Result) model.Result {
	r.Unverified = []model.UnverifiedItem{
		{Identity: model.ResourceIdentity{Type: "Class", Title: "App"}, Parameter: "access_key", Reason: model.UnverifiedSensitiveAbsent, Nodes: 1},
		{Identity: model.ResourceIdentity{Type: "File", Title: "/etc/a.conf"}, Parameter: "content", Reason: model.UnverifiedHistoricalContent, Nodes: 12},
	}
	return r
}

// The section is a notice: it names what could not be verified and says so,
// it is not labelled or worded as a warning, and without the list the output
// is exactly what it was before the section existed.
func TestUnverifiedNoticeInEveryFormat(t *testing.T) {
	plain := sampleResult()
	listed := withUnverified(sampleResult())

	text, err := Text(listed, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	html, err := HTML(listed, nil)
	if err != nil {
		t.Fatal(err)
	}
	junit, err := JUnit(listed, nil, JUnitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"text": string(text), "html": string(html), "junit": string(junit)} {
		for _, want := range []string{UnverifiedLabel, "Class[App] access_key", "File[/etc/a.conf] content", "the baseline retains no content digest"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	for _, want := range []string{"(1 node)", "(12 nodes)", UnverifiedNote} {
		if !strings.Contains(string(text), want) {
			t.Errorf("text lacks %q", want)
		}
	}
	section := string(text)[strings.Index(string(text), UnverifiedLabel):]
	if strings.Contains(section, "WARNING") || strings.Contains(section, "ERROR") {
		t.Errorf("the notice reads as a diagnostic:\n%s", section)
	}

	before, _ := Text(plain, nil, Options{})
	if strings.Contains(string(before), UnverifiedLabel) {
		t.Error("the section appears without a list")
	}
	for _, c := range []string{"Not verified"} {
		if h, _ := HTML(plain, nil); strings.Contains(string(h), c) {
			t.Error("the html section appears without a list")
		}
	}
}
