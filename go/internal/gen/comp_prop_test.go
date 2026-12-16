package gen

import (
	"testing"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// oneViewCorpus wraps flattened component defs in a single "/" view.
func oneViewCorpus(comps ...sm.ComponentDef) *sm.Corpus {
	return &sm.Corpus{Views: []sm.ViewDef{{Name: "V", Route: "/", Components: comps}}}
}

// listOverRow builds a manifest with a single list tool over rows=`row`
// returning each named property as a like-named field.
func listOverRow(row string, fields ...string) *Manifest {
	fm := map[string]FieldDef{}
	for _, f := range fields {
		fm[f] = FieldDef{Property: f}
	}
	return &Manifest{
		Version: 1, Name: "t", Corpus: ".",
		Tools: []ToolDef{{
			Name: "list", Mode: "live", EnsureView: "V",
			Returns: &ReturnDef{List: &ListRef{Rows: row, Fields: fm}},
		}},
	}
}

// prop declares a property from a deprecated string form, lowered by the
// sightmap library exactly as its loader would.
func prop(name, extract string) sm.ComponentPropertyDef {
	return sm.ComponentPropertyDef{Name: name, Extract: sm.LowerComponentExtract(extract)}
}

// objProp declares a property with the SEP-0017 object form.
func objProp(name string, e sm.Extract) sm.ComponentPropertyDef {
	return sm.ComponentPropertyDef{Name: name, Extract: e}
}

func hasDiag(diags []Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

// TestCompPropResolution locks in the SEP-0010 Comp.prop resolution: a
// PATH.prop extract compiles to the child component's selector expressed
// RELATIVE to its owner, carrying the leaf's kind. This is the path the
// todo/search goldens never exercise (they use raw-CSS extracts).
func TestCompPropResolution(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{
			prop("title", "Title.text"),     // single segment, single selector
			prop("code", "Badge.id"),        // leaf is attr=, carried through with within
			prop("multi", "Multi.text"),     // child has two selectors -> comma list
			prop("deep", "Wrap.Inner.text"), // multi-segment descendant chain
			prop("raw", ".legacy-css"),      // legacy raw-CSS extract, used verbatim
		}},
		sm.ComponentDef{Name: "Title", ParentChain: []string{"Row"}, Selectors: []string{".row .title"}, Properties: []sm.ComponentPropertyDef{prop("text", "text")}},
		sm.ComponentDef{Name: "Badge", ParentChain: []string{"Row"}, Selectors: []string{".row .badge"}, Properties: []sm.ComponentPropertyDef{prop("id", "attr=data-id")}},
		sm.ComponentDef{Name: "Multi", ParentChain: []string{"Row"}, Selectors: []string{".row .m", ".row .n"}, Properties: []sm.ComponentPropertyDef{prop("text", "text")}},
		sm.ComponentDef{Name: "Wrap", ParentChain: []string{"Row"}, Selectors: []string{".row .wrap"}, Properties: []sm.ComponentPropertyDef{prop("x", "text")}},
		sm.ComponentDef{Name: "Inner", ParentChain: []string{"Row", "Wrap"}, Selectors: []string{".row .wrap .inner"}, Properties: []sm.ComponentPropertyDef{prop("text", "text")}},
	)

	ir, diags := Compile(listOverRow("Row", "title", "code", "multi", "deep", "raw"), c)
	if HasErrors(diags) {
		t.Fatalf("unexpected errors:\n%s", Format(diags))
	}
	// A well-formed corpus like this must not warn (in particular the legacy
	// raw-CSS extract must resolve silently, not trip the Comp.prop warnings).
	if len(diags) != 0 {
		t.Errorf("expected no diagnostics, got:\n%s", Format(diags))
	}

	got := ir.Tools[0].Returns.Fields
	want := map[string]Extractor{
		"title": {Kind: "text", Within: ".title"},
		"code":  {Kind: "attr", Attr: "data-id", Within: ".badge"},
		"multi": {Kind: "text", Within: ".m, .n"},
		"deep":  {Kind: "text", Within: ".wrap .inner"},
		"raw":   {Kind: "text", Within: ".legacy-css"},
	}
	for name, w := range want {
		if g := got[name].Extractor; g != w {
			t.Errorf("field %q extractor = %+v, want %+v", name, g, w)
		}
	}
}

// TestRawTextExtract: `raw_text` (SEP-0013) compiles to its own extractor kind,
// both directly and carried through a PATH.prop leaf (the JetBlue
// SubFare.tier -> SubFareName.raw_text shape), so --via webmcp reads the node's
// own literal text instead of the welded accessible name.
func TestRawTextExtract(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "SubFare", Selectors: []string{".tile"}, Properties: []sm.ComponentPropertyDef{
			prop("direct", "raw_text"), // local raw_text
			prop("tier", "Name.text"),  // PATH.prop -> child leaf whose extract is raw_text
		}},
		sm.ComponentDef{Name: "Name", ParentChain: []string{"SubFare"}, Selectors: []string{".tile h3"}, Properties: []sm.ComponentPropertyDef{prop("text", "raw_text")}},
	)
	ir, diags := Compile(listOverRow("SubFare", "direct", "tier"), c)
	if HasErrors(diags) {
		t.Fatalf("unexpected errors:\n%s", Format(diags))
	}
	got := ir.Tools[0].Returns.Fields
	want := map[string]Extractor{
		"direct": {Kind: "raw_text"},
		"tier":   {Kind: "raw_text", Within: "h3"},
	}
	for name, w := range want {
		if g := got[name].Extractor; g != w {
			t.Errorf("field %q extractor = %+v, want %+v", name, g, w)
		}
	}
}

// TestExtractModeAliasRejected: the legacy inner_text/text_only aliases are
// rejected (as an error, matching `sightmap validate`) now that `text` yields
// rendered node text on both sides.
func TestExtractModeAliasRejected(t *testing.T) {
	for _, mode := range []string{"inner_text", "text_only"} {
		c := oneViewCorpus(
			sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{prop("t", mode)}},
		)
		_, diags := Compile(listOverRow("Row", "t"), c)
		if !hasDiag(diags, "compile.extract-mode") {
			t.Errorf("extract %q: expected compile.extract-mode; got:\n%s", mode, Format(diags))
		}
		if !HasErrors(diags) {
			t.Errorf("extract %q must be an error (parity with sightmap validate)", mode)
		}
	}
}

// TestCompPropResolvesInPredicates confirms the SAME resolution powers a
// compquery predicate (selection), not just a returns field.
func TestCompPropResolvesInPredicates(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "Card", Selectors: []string{".card"}, Properties: []sm.ComponentPropertyDef{prop("no", "Code.text")}},
		sm.ComponentDef{Name: "Code", ParentChain: []string{"Card"}, Selectors: []string{".card .code"}, Properties: []sm.ComponentPropertyDef{prop("text", "text")}},
	)
	m := &Manifest{Version: 1, Name: "t", Corpus: ".", Tools: []ToolDef{{
		Name: "pick", Mode: "live", EnsureView: "V",
		Steps: []map[string]StepBody{{"click": {Query: `Card[no*="B6"]`}}},
	}}}
	ir, diags := Compile(m, c)
	if HasErrors(diags) {
		t.Fatalf("unexpected errors:\n%s", Format(diags))
	}
	pred := ir.Tools[0].Steps[0].Query.Parts[0].Preds[0]
	if want := (Extractor{Kind: "text", Within: ".code"}); pred.Extractor != want {
		t.Errorf("predicate extractor = %+v, want %+v", pred.Extractor, want)
	}
}

// TestCompPropCycleGuard: a cyclic Comp.prop chain (A.x -> B.y -> A.x) must
// terminate with an error, not recurse forever.
func TestCompPropCycleGuard(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "A", Selectors: []string{".a"}, Properties: []sm.ComponentPropertyDef{prop("x", "B.y")}},
		sm.ComponentDef{Name: "B", ParentChain: []string{"A"}, Selectors: []string{".a .b"}, Properties: []sm.ComponentPropertyDef{prop("y", "A.x")}},
	)
	m := &Manifest{Version: 1, Name: "t", Corpus: ".", Tools: []ToolDef{{
		Name: "v", Mode: "live", EnsureView: "V",
		Returns: &ReturnDef{Value: &ValueRef{Query: "A", Property: "x"}},
	}}}
	_, diags := Compile(m, c) // must return, not hang
	if !hasDiag(diags, "compile.extract-cycle") {
		t.Fatalf("expected compile.extract-cycle; got:\n%s", Format(diags))
	}
}

// TestCompPropPrefixFallbackWarns: when a child's flattened selector is not a
// descendant of its owner (flattening didn't prepend it), relativization can't
// be done cleanly and we warn rather than emit a silently-wrong selector.
func TestCompPropPrefixFallbackWarns(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "Row", Selectors: []string{".row"}, Properties: []sm.ComponentPropertyDef{prop("weird", "Weird.text")}},
		sm.ComponentDef{Name: "Weird", ParentChain: []string{"Row"}, Selectors: []string{"#detached"}, Properties: []sm.ComponentPropertyDef{prop("text", "text")}},
	)
	_, diags := Compile(listOverRow("Row", "weird"), c)
	if !hasDiag(diags, "compile.extract-relsel") {
		t.Fatalf("expected compile.extract-relsel warning; got:\n%s", Format(diags))
	}
}

// TestQueryPartScopedToPrevious locks in that each compquery part after the
// first resolves inside the previous part's subtree. Child names are unique
// per-parent, not corpus-wide — several dropdowns each own a `Trigger` — and the
// view-wide name map keeps only one def per name. Resolving flatly made
// `AddMenu Trigger` compile to a different menu's trigger selector, so the tool
// clicked the wrong control (or nothing) on a real page.
func TestQueryPartScopedToPrevious(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "AddMenu", Selectors: []string{".add"}},
		sm.ComponentDef{Name: "Trigger", ParentChain: []string{"AddMenu"}, Selectors: []string{".add button"}},
		sm.ComponentDef{Name: "RowMenu", Selectors: []string{".row"}},
		// Declared last, so a flat last-wins name map resolves "Trigger" here.
		sm.ComponentDef{Name: "Trigger", ParentChain: []string{"RowMenu"}, Selectors: []string{".row button"}},
		// A grandchild: a compquery part is a descendant step, not a child step.
		sm.ComponentDef{Name: "Wrap", ParentChain: []string{"AddMenu"}, Selectors: []string{".add .wrap"}},
		sm.ComponentDef{Name: "Deep", ParentChain: []string{"AddMenu", "Wrap"}, Selectors: []string{".add .wrap .deep"}},
	)
	m := &Manifest{
		Version: 1, Name: "t", Corpus: ".",
		Tools: []ToolDef{{
			Name: "click_add", Mode: "live", EnsureView: "V",
			Steps: []map[string]StepBody{
				{"click": {Query: "AddMenu Trigger"}},
				{"click": {Query: "AddMenu Deep"}},
			},
		}},
	}

	ir, diags := Compile(m, c)
	if HasErrors(diags) {
		t.Fatalf("unexpected errors:\n%s", Format(diags))
	}

	want := [][]string{{".add", ".add button"}, {".add", ".add .wrap .deep"}}
	for i, step := range ir.Tools[0].Steps {
		for j, part := range step.Query.Parts {
			if got := part.Locators[0]; got != want[i][j] {
				t.Errorf("step %d part %d locator = %q, want %q", i, j, got, want[i][j])
			}
		}
	}
}

// TestQueryNonDescendantFallbackWarns: when a query names a part that isn't a
// modelled descendant of the previous part, compileQuery still falls back to a
// corpus-wide match (incomplete hierarchies keep compiling, and the runtime
// scopes by DOM containment), but it warns — that shape is usually an authoring
// typo that would otherwise surface only as a runtime "no element".
func TestQueryNonDescendantFallbackWarns(t *testing.T) {
	c := oneViewCorpus(
		sm.ComponentDef{Name: "AddMenu", Selectors: []string{".add"}},
		sm.ComponentDef{Name: "RowMenu", Selectors: []string{".row"}},
		// Trigger exists only under RowMenu — NOT under AddMenu.
		sm.ComponentDef{Name: "Trigger", ParentChain: []string{"RowMenu"}, Selectors: []string{".row button"}},
	)
	m := &Manifest{
		Version: 1, Name: "t", Corpus: ".",
		Tools: []ToolDef{{
			Name: "x", Mode: "live", EnsureView: "V",
			Steps: []map[string]StepBody{{"click": {Query: "AddMenu Trigger"}}},
		}},
	}
	_, diags := Compile(m, c)
	if HasErrors(diags) {
		t.Fatalf("non-descendant fallback should warn, not error:\n%s", Format(diags))
	}
	if findDiag(diags, "compile.query-descendant") == nil {
		t.Fatalf("expected compile.query-descendant warning; got:\n%s", Format(diags))
	}
}

// A tool's query is resolved by the in-page runtime, which knows `=`, `^=` and
// `*=`. The comparison operators sightmap's query grammar gained are for
// signals; a tool that used one would silently match as `=`, so it is refused.
func TestToolQueryRefusesComparisonOperators(t *testing.T) {
	c := oneViewCorpus(sm.ComponentDef{Name: "Row", Selectors: []string{".row"}})
	for _, q := range []string{`Row[n>=2]`, `Row[n!=x]`, `Row[n<3]`} {
		m := &Manifest{
			Version: 1, Name: "t", Corpus: ".",
			Tools: []ToolDef{{
				Name: "x", Mode: "live", EnsureView: "V",
				Steps: []map[string]StepBody{{"click": {Query: q}}},
			}},
		}
		_, diags := Compile(m, c)
		if findDiag(diags, "compile.query-op") == nil && findDiag(diags, "compile.query-parse") == nil {
			t.Errorf("%s: expected a refusal; got:\n%s", q, Format(diags))
		}
	}
}
