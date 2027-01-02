package wiki

import (
	"dartex/internal/lab"
	"fmt"
	"sort"
	"strings"
)

type Source struct {
	ID, Plugin, Target, Status, Observed, Summary string
	Facts                                         []lab.Fact       `json:"-"`
	PQC                                           []lab.PQCSurface `json:",omitempty"`
}

type Evidence struct {
	lab.Fact
	Source string
}

type Snapshot struct {
	Environment lab.Environment
	Analysis    string `json:",omitempty"`
	Published   string
	Sections    []Section
	Fields      []Field
	Pages       map[string]Page
	Sources     map[string]Source
}

// Each registered instance has an explicit set of synthetic assets it can
// describe. A collector cannot create unrelated pages or cross environments.
var assetScope = map[string]string{
	"linux":         "hosts/app-01 users/app-inventory services/reports",
	"linux-edge":    "hosts/edge-01 users/edge-inventory",
	"postgresql":    "datastores/orders users/report-reader users/report-auditor",
	"nginx":         "services/nginx",
	"apache":        "services/apache",
	"aws":           "network/aws",
	"kubernetes":    "clusters/reporting-kubernetes services/reporting-workload users/reports-k8s",
	"cloudflare":    "network/dns",
	"okta":          "overview network/okta users/alex",
	"preview-nginx": "services/website",
}

func Build(env lab.Environment, published string, sources []Source) Snapshot {
	snapshot := Snapshot{Environment: env, Published: published, Sections: Sections, Fields: Fields, Pages: Catalog(env), Sources: make(map[string]Source)}
	for _, source := range sources {
		snapshot.Sources[source.ID] = source
		for _, value := range source.Facts {
			p, ok := snapshot.Pages[value.Asset]
			if !ok || !allowedAsset(source.ID, value.Asset) {
				continue
			}
			if _, ok := snapshot.Pages[value.Link]; !ok {
				value.Link = ""
			}
			p.Facts = append(p.Facts, Evidence{value, source.ID})
			snapshot.Pages[value.Asset] = p
		}
	}
	return snapshot
}

func allowedAsset(source, asset string) bool {
	for _, allowed := range strings.Fields(assetScope[source]) {
		if allowed == asset {
			return true
		}
	}
	return false
}

func (s Snapshot) SourceIDs() []string {
	ids := make([]string, 0, len(s.Sources))
	for id := range s.Sources {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (s Snapshot) PageIDs() []string {
	ids := make([]string, 0, len(s.Pages))
	for id := range s.Pages {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

var inheritable = map[lab.Field]bool{lab.Auth: true, lab.Users: true, lab.Accounts: true, lab.Trust: true}

// Inherited reports only the identity and trust facts shared by parent scopes.
func (s Snapshot) Inherited(id string) []Page {
	var scopes []Page
	for parent := s.Pages[id].Parent; parent != ""; {
		scope := s.Pages[parent]
		context := Page{ID: scope.ID, Title: scope.Title}
		for _, fact := range scope.Facts {
			if inheritable[fact.Field] {
				context.Facts = append(context.Facts, fact)
			}
		}
		scopes = append(scopes, context)
		parent = scope.Parent
	}
	return scopes
}

var markdownLabel = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "<", "\\<", ">", "\\>")

func (s Snapshot) Markdown(id string) string {
	p := s.Pages[id]
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n%s\n", markdownLabel.Replace(p.Title), p.Purpose)
	if id == "overview" && s.Analysis != "" {
		fmt.Fprintf(&out, "\n## Inference summary\n\n%s\n", s.Analysis)
	}
	if p.Parent != "" {
		fmt.Fprintf(&out, "\nParent scope: [%s](%s)\n", markdownLabel.Replace(s.Pages[p.Parent].Title), markdownLink(id, p.Parent))
	}
	for _, section := range s.Sections {
		if id != "overview" {
			break
		}
		fmt.Fprintf(&out, "\n## %s\n\n", section.Title)
		for _, target := range s.PageIDs() {
			if strings.HasPrefix(target, section.ID+"/") {
				fmt.Fprintf(&out, "- [%s](%s)\n", markdownLabel.Replace(s.Pages[target].Title), markdownLink(id, target))
			}
		}
	}
	for _, section := range s.Fields {
		fmt.Fprintf(&out, "\n## %s\n\n", section.Title)
		found := false
		for _, evidence := range p.Facts {
			if evidence.Field != section.ID {
				continue
			}
			found = true
			s.writeEvidence(&out, id, evidence)
		}
		if !found {
			out.WriteString("No local evidence collected.\n")
		}
	}
	if p.Parent != "" {
		out.WriteString("\n## Inherited context\n\nParent configuration applies at its own scope. Confirm any effective access on this asset separately.\n")
		for parent := p.Parent; parent != ""; parent = s.Pages[parent].Parent {
			fmt.Fprintf(&out, "\n### [%s](%s)\n\n", markdownLabel.Replace(s.Pages[parent].Title), markdownLink(id, parent))
			for _, fact := range s.Pages[parent].Facts {
				if inheritable[fact.Field] {
					s.writeEvidence(&out, id, fact)
				}
			}
		}
	}
	outgoing, incoming := s.PageLinks(id)
	out.WriteString("\nLinks describe published evidence and declared relationships. A link alone does not establish permission.\n")
	for _, group := range []struct {
		title string
		links []PageReference
	}{{"Outgoing links", outgoing}, {"Incoming links", incoming}} {
		fmt.Fprintf(&out, "\n## %s\n\n", group.title)
		if len(group.links) == 0 {
			out.WriteString("No asset links in this revision.\n")
		}
		for _, ref := range group.links {
			fmt.Fprintf(&out, "### [%s](%s)\n\n", markdownLabel.Replace(s.Pages[ref.Page].Title), markdownLink(id, ref.Page))
			for _, label := range ref.Labels {
				fmt.Fprintf(&out, "- Declared relationship · %s\n", label)
			}
			for _, fact := range ref.Facts {
				s.writeEvidence(&out, id, fact)
			}
		}
	}
	s.writeAlerting(&out, p)
	out.WriteString("\n## Mitigation options\n\n")
	for _, m := range p.Mitigations {
		fmt.Fprintf(&out, "### %s\n\nImpact: %s\n\nVerification: %s\n\n", m.Action, m.Impact, m.Verify)
	}
	return out.String()
}

func (s Snapshot) writeEvidence(out *strings.Builder, id string, entry Evidence) {
	source := s.Sources[entry.Source]
	fmt.Fprintf(out, "- %s [%s · %s · %s]", entry.Text, source.Plugin, source.Status, source.Observed)
	if entry.Link != "" {
		fmt.Fprintf(out, " [%s](%s)", markdownLabel.Replace(s.Pages[entry.Link].Title), markdownLink(id, entry.Link))
	}
	out.WriteByte('\n')
}

func markdownLink(from, to string) string {
	if to == "overview" {
		return "../index.md"
	}
	if from == "overview" {
		return to + ".md"
	}
	return "../" + to + ".md"
}

// AddInventory binds a validated registration to one stable page. Its health
// check cannot contribute facts to other machines, users or scopes.
func (s Snapshot) AddInventory(source Source, host bool, section string) {
	kind, purpose := "network/", "Read-only inventory for a registered cloud source."
	if section == "services" || section == "datastores" {
		kind, purpose = section+"/", "Service availability measured by the configured health check."
	}
	if host {
		kind, purpose = "hosts/", "Registered host reporting capacity health."
	}
	id := kind + source.ID
	p := page(id, source.Target, purpose, "overview", option("Pause this source and verify the last successful report.", "The wiki retains earlier evidence while this source is paused.", "Confirm the source identity and review the next authenticated report before relying on it."))
	for _, f := range source.Facts {
		if f.Asset == id && f.Field == lab.Inventory && f.Link == "" {
			p.Facts = append(p.Facts, Evidence{f, source.ID})
		}
	}
	s.Pages[id] = p
}

// AddMariaDBInventory joins SQL observations to the datastore already used by
// the corresponding health source when both checks target the same service.
func (s Snapshot) AddMariaDBInventory(source Source, existing string) string {
	observedAsset := "datastores/" + source.ID
	p, found := s.Pages[existing]
	if !found {
		p = page(observedAsset, source.Target, "MariaDB datastore in this environment.", "overview",
			option("Review access for the affected database identity.", "Changing an application account can interrupt database access.", "Check current application connections and verify approved consumers still work."))
	} else {
		p.Purpose = "MariaDB datastore with availability and read-only SQL metadata."
	}
	for _, value := range source.Facts {
		if value.Asset != observedAsset || value.Link != "" {
			continue
		}
		switch value.Field {
		case lab.Auth, lab.Accounts, lab.Software, lab.Inventory:
			value.Asset = p.ID
			p.Facts = append(p.Facts, Evidence{value, source.ID})
		}
	}
	s.Pages[p.ID] = p
	return p.ID
}
