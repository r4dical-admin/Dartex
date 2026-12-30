package wiki

import (
	"strings"
	"testing"

	"dartex/internal/lab"
)

func TestPageLinksIdentityEvidence(t *testing.T) {
	s := Build(lab.Environment{ID: "lab", Name: "Reporting"}, "", []Source{
		{ID: "linux", Plugin: "SSH", Status: "Collected", Observed: "2026-12-30T10:00:00Z", Facts: []lab.Fact{
			{Asset: "hosts/app-01", Field: lab.Users, Text: "Inventory account accepted.", Link: "users/app-inventory"},
			{Asset: "users/app-inventory", Field: lab.Auth, Text: "Authenticated to the constrained command.", Link: "hosts/app-01"},
			{Asset: "services/reports", Field: lab.Accounts, Text: "Configured PostgreSQL role: report-reader.", Link: "users/report-reader"},
		}},
		{ID: "postgresql", Plugin: "PostgreSQL", Status: "Check failed", Observed: "2026-12-29T10:00:00Z", Facts: []lab.Fact{
			{Asset: "users/report-reader", Field: lab.Access, Text: "No SELECT grant on daily_totals.", Link: "datastores/orders"},
		}},
	})
	out, in := s.PageLinks("users/app-inventory")
	if len(out) != 1 || out[0].Page != "hosts/app-01" || len(out[0].Facts) != 1 {
		t.Fatalf("host authentication missing: %+v", out)
	}
	if len(in) != 1 || in[0].Page != "hosts/app-01" || in[0].Facts[0].Field != lab.Users {
		t.Fatalf("host account backlink missing: %+v", in)
	}
	_, in = s.PageLinks("users/report-reader")
	found := false
	for _, ref := range in {
		if ref.Page == "services/reports" && len(ref.Facts) == 1 && ref.Facts[0].Field == lab.Accounts {
			found = true
		}
	}
	if !found {
		t.Fatalf("service-account usage missing: %+v", in)
	}
	md := s.Markdown("users/report-reader")
	for _, text := range []string{"## Outgoing links", "## Incoming links", "Configured PostgreSQL role: report-reader.", "No SELECT grant", "Check failed", "2026-12-29T10:00:00Z"} {
		if !strings.Contains(md, text) {
			t.Errorf("Markdown lacks %q", text)
		}
	}
	context := strings.Join(s.SearchContext(s.Pages["users/report-reader"], nil), " ")
	if !strings.Contains(context, "Configured PostgreSQL role: report-reader.") {
		t.Error("search omits incoming service-account evidence")
	}
}

func TestPageLinksDoNotInventAccess(t *testing.T) {
	s := Snapshot{Pages: map[string]Page{
		"overview":   {ID: "overview", Facts: []Evidence{{Fact: lab.Fact{Field: lab.Users, Link: "users/alex", Text: "Group member"}}}},
		"users/alex": {ID: "users/alex", Parent: "overview", Links: []Link{{Target: "missing", Label: "Unresolved"}}},
		"hosts/app": {ID: "hosts/app", Parent: "overview", Facts: []Evidence{
			{Fact: lab.Fact{Link: "hosts/app", Text: "Self reference"}},
		}},
	}}
	out, in := s.PageLinks("users/alex")
	if len(out) != 1 || out[0].Page != "overview" || len(in) != 1 || in[0].Page != "overview" {
		t.Fatalf("unexpected links: outgoing=%+v incoming=%+v", out, in)
	}
	for _, ref := range append(out, in...) {
		if ref.Page == "hosts/app" {
			t.Error("shared scope must not establish a host-access link")
		}
	}
	if out, in := s.PageLinks("missing"); len(out)+len(in) != 0 {
		t.Error("missing pages must not have links")
	}
}
