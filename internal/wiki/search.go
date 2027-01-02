package wiki

// SearchContext returns the content shown alongside the page's own purpose
// and mitigation options. Navigation that appears on every page is excluded.
func (s Snapshot) SearchContext(page Page, children []string) []string {
	var content []string
	if page.Alerting != nil {
		content = append(content, page.Alerting.CoverageGap)
		for _, option := range page.Alerting.Recommendations {
			content = append(content, option.Title, option.Signal, option.Condition, option.Rationale)
		}
	}
	addFact := func(fact Evidence) {
		source := s.Sources[fact.Source]
		content = append(content, fact.Text, s.Pages[fact.Link].Title, source.Plugin, source.Status, source.Observed)
	}
	for _, fact := range page.Facts {
		addFact(fact)
	}
	for parent := page.Parent; parent != ""; {
		scope := s.Pages[parent]
		content = append(content, scope.Title)
		for _, fact := range scope.Facts {
			if inheritable[fact.Field] {
				addFact(fact)
			}
		}
		parent = scope.Parent
	}
	outgoing, incoming := s.PageLinks(page.ID)
	for _, refs := range [][]PageReference{outgoing, incoming} {
		for _, ref := range refs {
			content = append(content, s.Pages[ref.Page].Title)
			content = append(content, ref.Labels...)
			for _, fact := range ref.Facts {
				addFact(fact)
			}
		}
	}
	if page.ID == "overview" {
		content = append(content, s.Environment.Description, s.Analysis)
		for _, id := range s.SourceIDs() {
			source := s.Sources[id]
			content = append(content, source.Plugin, source.Target, source.Status, source.Summary)
		}
	} else {
		content = append(content, children...)
	}
	return content
}
