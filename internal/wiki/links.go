package wiki

// PageReference groups explicit links to one page. Facts retain their source
// and original wording: a link can describe a denied grant or an old sample,
// and never establishes access by itself.
type PageReference struct {
	Page   string
	Labels []string
	Facts  []Evidence
}

// PageLinks resolves outgoing links and backlinks within this snapshot only.
// Inherited facts are not copied into the relationship graph.
func (s Snapshot) PageLinks(id string) (outgoing, incoming []PageReference) {
	if _, ok := s.Pages[id]; !ok {
		return
	}
	add := func(items *[]PageReference, target, label string, evidence *Evidence) {
		for i := range *items {
			if (*items)[i].Page == target {
				if evidence != nil {
					(*items)[i].Facts = append((*items)[i].Facts, *evidence)
				} else {
					(*items)[i].Labels = append((*items)[i].Labels, label)
				}
				return
			}
		}
		ref := PageReference{Page: target}
		if evidence != nil {
			ref.Facts = []Evidence{*evidence}
		} else {
			ref.Labels = []string{label}
		}
		*items = append(*items, ref)
	}
	link := func(from, to, label string, evidence *Evidence) {
		if from == to || s.Pages[to].ID == "" {
			return
		}
		if from == id {
			add(&outgoing, to, label, evidence)
		}
		if to == id {
			add(&incoming, from, label, evidence)
		}
	}
	for _, from := range s.PageIDs() {
		p := s.Pages[from]
		for _, f := range p.Facts {
			link(from, f.Link, "", &f)
		}
		for _, l := range p.Links {
			link(from, l.Target, l.Label, nil)
		}
		link(from, p.Parent, "Parent scope", nil)
	}
	return
}
