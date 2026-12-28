package gen

import (
	"encoding/json"
	"os"
	"testing"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// extractObjectDir is the todo example rewritten with the SEP-0017 object form
// (`extract: { from: dom.text }`, `{ from: dom.attr, path: ... }`,
// `{ from: component, path: TodoText.text }`) in place of the deprecated strings.
// The tool layer is unchanged.
const extractObjectDir = "testdata/extract_object"

// TestExtractObjectFormMatchesLegacy: the object form and the legacy string
// forms are the same corpus to sightkick, so the fixture must compile to
// byte-identical IR as the legacy-form todo example (its golden). The loader
// lowers both to one sm.Extract; sightkick reads neither syntax itself.
func TestExtractObjectFormMatchesLegacy(t *testing.T) {
	ir, diags, err := Build(extractObjectDir)
	if err != nil {
		t.Fatalf("build error: %v", err)
	}
	if HasErrors(diags) {
		t.Fatalf("unexpected diagnostics:\n%s", Format(diags))
	}
	got, err := json.MarshalIndent(ir, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("object-form corpus compiled to different IR than the legacy-form todo golden.\n--- got ---\n%s", got)
	}
}

// TestExtractObjectForms: the object form resolves to the same extractors as
// the legacy strings, including through a component path; pattern and
// dom.state compile to the extractor's pattern and its `state` kind; and a
// directive the IR cannot express (join, Name[]) is a compile error rather
// than a read that silently drops part of what was asked.
func TestExtractObjectForms(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{
			objProp("title", sm.Extract{From: sm.FromComponent, Path: "Title.text"}),
			objProp("has", sm.Extract{From: sm.FromComponentExists, Path: "Badge"}),
			objProp("code", sm.Extract{From: sm.FromComponent, Path: "Badge.id"}),
			objProp("raw", sm.Extract{From: sm.FromDOMRawText}),
		}},
		sm.ComponentDef{Name: "Title", ParentChain: []string{"Row"}, Selectors: []string{".row .title"}, Properties: []sm.ComponentPropertyDef{objProp("text", sm.Extract{From: sm.FromDOMText})}},
		sm.ComponentDef{Name: "Badge", ParentChain: []string{"Row"}, Selectors: []string{".row .badge"}, Properties: []sm.ComponentPropertyDef{objProp("id", sm.Extract{From: sm.FromDOMAttr, Path: "data-id"})}},
	)
	ir, diags := Compile(listOverRow("Row", "title", "has", "code", "raw"), c)
	if len(diags) != 0 {
		t.Fatalf("expected no diagnostics, got:\n%s", Format(diags))
	}
	want := map[string]Extractor{
		"title": {Kind: "text", Within: ".title"},
		"has":   {Kind: "exists", Within: ".badge"},
		"code":  {Kind: "attr", Attr: "data-id", Within: ".badge"},
		"raw":   {Kind: "raw_text"},
	}
	for name, w := range want {
		if g := ir.Tools[0].Returns.Fields[name].Extractor; g != w {
			t.Errorf("field %q extractor = %+v, want %+v", name, g, w)
		}
	}

	for name, tc := range map[string]struct {
		e    sm.Extract
		want Extractor
	}{
		"pattern": {sm.Extract{From: sm.FromDOMRawText, Pattern: `\$(\d+)`}, Extractor{Kind: "raw_text", Pattern: `\$(\d+)`}},
		"state":   {sm.Extract{From: sm.FromDOMState, Path: "checked"}, Extractor{Kind: "state", Attr: "checked"}},
	} {
		c := oneViewCorpus(sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{objProp("p", tc.e)}})
		ir, diags := Compile(listOverRow("Row", "p"), c)
		if len(diags) != 0 {
			t.Fatalf("%s: expected no diagnostics, got:\n%s", name, Format(diags))
		}
		if g := ir.Tools[0].Returns.Fields["p"].Extractor; g != tc.want {
			t.Errorf("%s: extractor = %+v, want %+v", name, g, tc.want)
		}
	}

	for name, e := range map[string]sm.Extract{
		"multi": {From: sm.FromComponent, Path: "Title[].text", Join: ","},
	} {
		c := oneViewCorpus(
			sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{objProp("p", e)}},
			sm.ComponentDef{Name: "Title", ParentChain: []string{"Row"}, Selectors: []string{".row .title"}, Properties: []sm.ComponentPropertyDef{objProp("text", sm.Extract{From: sm.FromDOMText})}},
		)
		_, diags := Compile(listOverRow("Row", "p"), c)
		if !hasDiag(diags, "compile.extract-unsupported") {
			t.Errorf("%s: expected compile.extract-unsupported, got:\n%s", name, Format(diags))
		}
	}
}
