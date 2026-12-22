package signals

import (
	"strings"
	"testing"
)

// Component predicates take `!=`, `>=`, `<=`, `>` and `<` as well as `=`, `^=`
// and `*=` (dok §2): in states, lists and clicks, in recognition, and in lint.
// sightmap's compquery reads them, so the CLI driver passes them through.

func TestComponentPredicateOperatorsParse(t *testing.T) {
	l := loadRun(t, "component-ops")
	cases := map[string]string{"TwoOrMoreLeft": ">=", "NotThisOne": "!="}
	for sig, op := range cases {
		n := l.r.sigs[sig].Match
		q := n.Query
		if n.Kind == KState {
			q = n.State.Query
		}
		if got := q.Parts[0].Preds[0].Op; got != op {
			t.Errorf("%s: op = %q, want %q", sig, got, op)
		}
	}
	// A chain keeps them on the compound they were written on.
	click := l.r.sigs["TickAnOpenRow"].Match.Children[0].Query
	if len(click.Parts) != 2 || click.Parts[0].Preds[0].Op != "!=" || len(click.Parts[1].Preds) != 0 {
		t.Errorf("chain = %+v", click.Parts)
	}
}

func TestComponentPredicateOperatorsReachTheDriver(t *testing.T) {
	l := loadRun(t, "component-ops")
	f := &fakeBackend{}
	var asked []string
	f.expect = func(q string, o ExpectOpts) ExpectResult { asked = append(asked, q); return ExpectResult{OK: true} }
	var got []string
	f.rows = func(q string, props []string) []map[string]string {
		got = append(got, q)
		return []map[string]string{{"id": "seed-1"}, {"id": "seed-3"}}
	}
	// A pattern of states only: verified, as a precondition's holds are.
	plan, err := InvertDrive(l, "rows", l.r.sigs["OpenRows"].Match, Options{Env: "test-cli", Verify: true})
	if err != nil {
		t.Fatal(err)
	}
	if tr := newRunner(l, f).Run(plan); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	// The state is an expect on the query as written (values quoted); the list
	// is a read of the same query.
	if len(asked) == 0 || asked[0] != `TodoItem[completed!="true"]` {
		t.Errorf("expect asked %v", asked)
	}
	if len(got) == 0 || got[0] != `TodoItem[completed!="true"]` {
		t.Errorf("get asked %v", got)
	}

	f = &fakeBackend{}
	var counted []string
	f.expect = func(q string, o ExpectOpts) ExpectResult { counted = append(counted, q); return ExpectResult{OK: true} }
	plan, err = InvertDrive(l, "count", l.r.sigs["TwoOrMoreLeft"].Match, Options{Env: "test-cli", Verify: true})
	if err != nil {
		t.Fatal(err)
	}
	if tr := newRunner(l, f).Run(plan); !tr.OK || len(counted) == 0 || counted[0] != `ItemCount[count>="2"]` {
		t.Fatalf("an ordering is passed through: %v %+v", counted, tr.Failure)
	}
	f = &fakeBackend{}
	var clicked string
	f.onClick = func(_ *fakeBackend, q string) { clicked = q }
	if tr := newRunner(l, f).Run(mustInvert(t, l, "TickAnOpenRow", Options{})); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if clicked != `TodoItem[completed!="true"] TodoCheckbox` {
		t.Errorf("click = %q", clicked)
	}
}

func TestComponentPredicateOperatorsInASample(t *testing.T) {
	l := loadRun(t, "component-ops")
	// The rows sampled are judged by the predicates the query carries.
	open := rec(nil, ob("TodoItem", 10, row("id", "a", "completed", "true"), row("id", "b", "completed", "false")))
	if res := l.RecognizeSignal(open, "OpenRows"); len(res.Matches) != 1 {
		t.Errorf("an open row is there: %+v (%s)", res.Matches, res.Why)
	}
	done := rec(nil, ob("TodoItem", 10, row("id", "a", "completed", "true")))
	if res := l.RecognizeSignal(done, "OpenRows"); len(res.Matches) != 0 {
		t.Errorf("every row done: %d", len(res.Matches))
	}
	// A row that doesn't say is not "true" either.
	if res := l.RecognizeSignal(rec(nil, ob("TodoItem", 10, row("id", "a"))), "OpenRows"); len(res.Matches) != 1 {
		t.Errorf("a missing property satisfies !=: %d", len(res.Matches))
	}
	many := rec(nil, ob("ItemCount", 10, row("count", "10")))
	if res := l.RecognizeSignal(many, "TwoOrMoreLeft"); len(res.Matches) != 1 {
		t.Errorf("10 >= 2 as numbers: %d (%s)", len(res.Matches), res.Why)
	}
	one := rec(nil, ob("ItemCount", 10, row("count", "1")))
	if res := l.RecognizeSignal(one, "TwoOrMoreLeft"); len(res.Matches) != 0 {
		t.Errorf("1 >= 2: %d", len(res.Matches))
	}
}

func TestComponentPredicateOperatorsInAClickRecognition(t *testing.T) {
	l := loadRun(t, "component-ops")
	hit := rec([]*Event{click(t, 0, `TodoItem[text="y"][id="seed-3"]`)})
	if res := l.RecognizeSignal(hit, "NotThisOne"); len(res.Matches) != 1 {
		t.Errorf("a different text and an id past seed-2: %d (%s)", len(res.Matches), res.Why)
	}
	for _, miss := range []string{`TodoItem[text="x"][id="seed-3"]`, `TodoItem[text="y"][id="seed-1"]`, `TodoItem[id="seed-3"]`} {
		if res := l.RecognizeSignal(rec([]*Event{click(t, 0, miss)}), "NotThisOne"); len(res.Matches) != 0 {
			t.Errorf("%s should not match", miss)
		}
	}
}

func TestComponentPredicateOperatorsInLint(t *testing.T) {
	src := func(pred string) *Report {
		return lintSrc(t, map[string]string{"x.yaml": "version: 1\nsignals:\n  - name: S\n    match:\n      state: '" + pred + "'\n"})
	}
	if rep := src("ItemCount[count>=2]"); HasErrors(rep.Diagnostics) {
		t.Errorf("%s", formatAll(rep))
	}
	if rep := src("TodoItem[completed!=true][text^=Buy]"); HasErrors(rep.Diagnostics) {
		t.Errorf("%s", formatAll(rep))
	}
	if rep := src("ItemCount[cuont>=2]"); !strings.Contains(formatAll(rep), `did you mean "count"`) {
		t.Errorf("a misspelled property under an ordering is caught:\n%s", formatAll(rep))
	}
	// A capture under an ordering reads; it can't bind (dok §2).
	rep := src("ItemCount[count>=$n]")
	if !strings.Contains(formatAll(rep), "$n") {
		t.Errorf("an unbound capture under >= is a finding:\n%s", formatAll(rep))
	}
}

func TestComponentPredicateOperatorsReadABoundCapture(t *testing.T) {
	l := loadRun(t, "component-ops")
	for _, c := range []struct {
		first, second string
		want          int
	}{
		{"seed-1", "seed-2", 1},
		{"seed-2", "seed-1", 0},
		{"seed-2", "seed-2", 0},
	} {
		r := rec([]*Event{
			click(t, 0, `TodoItem[id="`+c.first+`"]`),
			click(t, 10, `TodoItem[id="`+c.second+`"]`),
		})
		if res := l.RecognizeSignal(r, "ThenALaterRow"); len(res.Matches) != c.want {
			t.Errorf("%s then %s: %d matches, want %d (%s)", c.first, c.second, len(res.Matches), c.want, res.Why)
		}
	}
}

// cmpPred asks sightmap's component query, so a recognized record reads a
// predicate as the live page does.
func TestCmpPredReadsAsTheDriversQueryDoes(t *testing.T) {
	cases := []struct {
		name      string
		op        string
		have      string
		present   bool
		want      string
		ci        bool
		wantMatch bool
	}{
		{"!= on 1.0 vs 1 is different", "!=", "1.0", true, "1", false, true},
		{"!= on equal values", "!=", "1", true, "1", false, false},
		{"!= folds case when ci", "!=", "ABC", true, "abc", true, false},
		{"!= absent, non-empty operand", "!=", "", false, "x", false, true},
		{"!= absent, empty operand", "!=", "", false, "", false, false},
		{">= absent", ">=", "", false, "0", false, false},
		{">= reads numbers", ">=", "10", true, "2", false, true},
		{"< reads dates as strings", "<", "2026-03-04", true, "2026-04-01", false, true},
		{"> compares integers exactly", ">", "9007199254740993", true, "9007199254740992", false, true},
		{"<= on NaN is a string", "<=", "NaN", true, "2", false, false},
		{"< on 0x10 is a string", "<", "0x10", true, "5", false, true},
	}
	for _, c := range cases {
		if got := cmpPred(c.op, c.have, c.present, c.want, c.ci); got != c.wantMatch {
			t.Errorf("%s: cmpPred(%q, %q, %v, %q, %v) = %v, want %v", c.name, c.op, c.have, c.present, c.want, c.ci, got, c.wantMatch)
		}
	}
}
