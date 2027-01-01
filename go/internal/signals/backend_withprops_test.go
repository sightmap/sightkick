package signals

import "testing"

// A state's conditions on the last component go into the query sightmap's `browser expect`
// takes, before an occurrence index.
func TestWithProps(t *testing.T) {
	for _, c := range []struct {
		q     string
		props []string
		want  string
	}{
		{"IssueRow", []string{"visible=true"}, `IssueRow[visible="true"]`},
		{"IssueRow", []string{"visible=true", "disabled!=true"}, `IssueRow[visible="true"][disabled!="true"]`},
		{`Page Row[id="a"]`, []string{"note="}, `Page Row[id="a"][note=""]`}, // absent or empty
		{"Row", []string{"note!="}, `Row[note!=""]`},
		{"Row#2", []string{"visible=true"}, `Row[visible="true"]#2`},
		{"Row", []string{"text=Count != 3"}, `Row[text="Count != 3"]`}, // the first = is the operator
		{"Row", []string{`text=say "hi"`}, `Row[text="say \"hi\""]`},
		{"Row", nil, "Row"},
	} {
		got, err := withProps(c.q, c.props)
		if len(c.props) == 0 {
			got, err = c.q, nil
		}
		if err != nil || got != c.want {
			t.Errorf("withProps(%q, %v) = %q, %v; want %q", c.q, c.props, got, err, c.want)
		}
	}
	if _, err := withProps("", []string{"visible=true"}); err == nil {
		t.Error("props without a query were accepted")
	}
	if _, err := withProps("Row", []string{"visible"}); err == nil {
		t.Error("a prop with no operator was accepted")
	}
}
