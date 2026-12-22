package signals

import (
	"path/filepath"
	"strings"
	"testing"
)

func selectApp() *Loaded {
	mk := func(file, name, env string) *Check { return &Check{Pos: Pos{File: file}, Name: name, Env: env} }
	return &Loaded{SkDir: filepath.Join("app", ".sightkick"), Doc: &Doc{Checks: []*Check{
		mk("issue.yaml", "LoadIssue", "test-cli"),
		mk("issue.yaml", "FavoriteIssue", "test-cli"),
		mk("cycles.yaml", "ListCycles", "test-cli"),
		mk("style.yaml", "style/ViewBar on issues@desktop", "test-cli"),
		mk("style.yaml", "style/Tab[current=page] on issues@mobile", "test-mobile"),
		mk("style.yaml", "style/AppShell@desktop", "test-cli"),
	}}}
}

func selected(t *testing.T, s Selector) string {
	t.Helper()
	cs, err := selectApp().SelectChecks(s)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return strings.Join(names, "|")
}

func TestSelectChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		sel  Selector
		want string
	}{
		{"all", Selector{}, "LoadIssue|FavoriteIssue|ListCycles|style/ViewBar on issues@desktop|style/Tab[current=page] on issues@mobile|style/AppShell@desktop"},
		{"a file", Selector{Files: []string{"issue.yaml"}}, "LoadIssue|FavoriteIssue"},
		{"a path to a file", Selector{Files: []string{filepath.Join("app", ".sightkick", "cycles.yaml")}}, "ListCycles"},
		{"files are any-of", Selector{Files: []string{"issue.yaml", "cycles.yaml"}}, "LoadIssue|FavoriteIssue|ListCycles"},
		{"a pattern with spaces", Selector{Match: []string{"style/*on issues*"}}, "style/ViewBar on issues@desktop|style/Tab[current=page] on issues@mobile"},
		{"brackets are literal", Selector{Match: []string{"style/Tab[current=page]*"}}, "style/Tab[current=page] on issues@mobile"},
		{"a pattern without a star is exact", Selector{Match: []string{"LoadIssue"}}, "LoadIssue"},
		{"file and pattern intersect", Selector{Files: []string{"style.yaml"}, Match: []string{"*@desktop"}}, "style/ViewBar on issues@desktop|style/AppShell@desktop"},
		{"environment", Selector{Env: "test-mobile"}, "style/Tab[current=page] on issues@mobile"},
		{"names keep their order", Selector{Names: []string{"ListCycles", "LoadIssue"}}, "ListCycles|LoadIssue"},
		{"names and a file", Selector{Names: []string{"ListCycles", "LoadIssue"}, Files: []string{"issue.yaml"}}, "LoadIssue"},
		{"shard 1/3", Selector{Shard: 1, ShardOf: 3}, "LoadIssue|style/ViewBar on issues@desktop"},
		{"shard 3/3", Selector{Shard: 3, ShardOf: 3}, "ListCycles|style/AppShell@desktop"},
		{"shard of a file", Selector{Files: []string{"style.yaml"}, Shard: 2, ShardOf: 2}, "style/Tab[current=page] on issues@mobile"},
	} {
		if got := selected(t, tc.sel); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestSelectChecksShardsPartition(t *testing.T) {
	seen := map[string]int{}
	for i := 1; i <= 4; i++ {
		cs, err := selectApp().SelectChecks(Selector{Shard: i, ShardOf: 4})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			seen[c.Name]++
		}
	}
	if len(seen) != 6 {
		t.Errorf("shards cover %d of 6 checks", len(seen))
	}
	for n, k := range seen {
		if k != 1 {
			t.Errorf("%s is in %d shards", n, k)
		}
	}
}

func TestSelectChecksEmptyShard(t *testing.T) {
	cs, err := selectApp().SelectChecks(Selector{Files: []string{"cycles.yaml"}, Shard: 2, ShardOf: 2})
	if err != nil || len(cs) != 0 {
		t.Fatalf("a shard past the end of a small selection is empty, not an error: %v %v", cs, err)
	}
}

func TestSelectChecksErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		sel  Selector
		want string
	}{
		{"unknown name", Selector{Names: []string{"Nope"}}, `no check "Nope"`},
		{"file without checks", Selector{Files: []string{"signals.yaml"}}, "files declaring checks: cycles.yaml, issue.yaml, style.yaml"},
		{"empty selection", Selector{Files: []string{"issue.yaml"}, Match: []string{"style/*"}}, "no checks to run"},
	} {
		_, err := selectApp().SelectChecks(tc.sel)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}
