package main

import (
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"dartex/internal/lab"
)

type wikiMatch struct {
	Environment, Name, Page, Title, Snippet, Section string
	rank                                             int
}

func (s *Server) searchWiki(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	terms := strings.Fields(strings.ToLower(query.Get("q")))
	environment, revision := query.Get("environment"), query.Get("rev")
	if len(terms) == 0 || utf8.RuneCountInString(query.Get("q")) > 120 || revision != "" && environment == "" {
		http.Error(w, "Enter a search of 1 to 120 characters and an environment for a pinned revision.", http.StatusBadRequest)
		return
	}

	// Capture only active, authorized revisions. Files are immutable after publication.
	s.Lock()
	environments := s.visibleEnvironments(s.actor(r))
	revisions := make(map[string]string, len(environments))
	for _, env := range environments {
		revisions[env.ID] = s.state.Revisions[env.ID]
	}
	s.Unlock()
	if _, allowed := revisions[environment]; environment != "" && !allowed {
		http.NotFound(w, r)
		return
	}

	results := []wikiMatch{}
	for _, env := range environments {
		if environment != "" && environment != env.ID {
			continue
		}
		latest := revisions[env.ID]
		if latest == "" && revision == "" {
			continue
		}
		version, err := s.searchWikiVersion(env.ID, latest, revision)
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err == nil {
			results, err = s.matchWikiVersion(results, env, version, terms)
		}
		if err != nil {
			http.Error(w, "Wiki search is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
	}
	slices.SortFunc(results, func(a, b wikiMatch) int {
		if a.rank != b.rank {
			return b.rank - a.rank
		}
		return strings.Compare(strings.ToLower(a.Title)+"\x00"+a.Environment+"\x00"+a.Page,
			strings.ToLower(b.Title)+"\x00"+b.Environment+"\x00"+b.Page)
	})
	jsonReply(w, results)
}

func (s *Server) searchWikiVersion(env, latest, revision string) (wikiVersion, error) {
	if revision == "" || revision == latest {
		return readWikiVersion(s.app, env, latest)
	}
	versions, err := s.wikiHistory(env, latest)
	if err != nil {
		return wikiVersion{}, err
	}
	for _, version := range versions {
		if version.ID == revision {
			return version, nil
		}
	}
	return wikiVersion{}, fs.ErrNotExist
}

func (s *Server) matchWikiVersion(results []wikiMatch, env lab.Environment, version wikiVersion, terms []string) ([]wikiMatch, error) {
	tree, err := s.wikiTree(version)
	if errors.Is(err, fs.ErrNotExist) {
		// Imported single-page revisions predate the structured wiki.
		markdown, err := s.readWikiFile(version, "index.md")
		if errors.Is(err, fs.ErrNotExist) {
			return results, nil
		}
		if err != nil {
			return nil, err
		}
		match := wikiMatch{Environment: env.ID, Name: env.Name, Page: "overview", Title: env.Name}
		if match.matches(terms, env.Description, []string{string(markdown)}, nil) {
			results = append(results, match)
		}
		return results, nil
	}
	if err != nil {
		return nil, err
	}
	children := make(map[string][]string)
	for _, id := range tree.PageIDs() {
		page := tree.Pages[id]
		children[page.Parent] = append(children[page.Parent], page.Title, page.Purpose)
	}
	for _, page := range tree.Pages {
		body := tree.SearchContext(page, children[page.ID])
		if _, edited := version.Files[editFile(page.ID)]; edited {
			markdown, err := s.readWikiFile(version, editFile(page.ID))
			if err != nil {
				return nil, err
			}
			body = append(body, string(markdown))
		}
		var mitigations []string
		for _, option := range page.Mitigations {
			mitigations = append(mitigations, option.Action, option.Impact, option.Verify)
		}
		match := wikiMatch{Environment: env.ID, Name: env.Name, Page: page.ID, Title: page.Title}
		if match.matches(terms, page.Purpose, body, mitigations) {
			results = append(results, match)
		}
	}
	return results, nil
}

func (m *wikiMatch) matches(terms []string, purpose string, body, mitigations []string) bool {
	title := strings.ToLower(m.Title + " " + m.Page)
	content := append([]string{purpose}, body...)
	content = append(content, mitigations...)
	text := strings.ToLower(strings.Join(content, " "))
	for _, term := range terms {
		switch {
		case strings.Contains(title, term):
			m.rank += 4
		case strings.Contains(text, term):
			m.rank++
		default:
			return false
		}
	}
	m.Snippet = wikiExcerpt(purpose, "")
	best := 0
	for i, passage := range content {
		lower := strings.ToLower(passage)
		count, first := 0, ""
		for _, term := range terms {
			if strings.Contains(lower, term) {
				count++
				if first == "" {
					first = term
				}
			}
		}
		if count > best {
			best = count
			m.Snippet = wikiExcerpt(passage, first)
			if i > len(body) {
				m.Section = "mitigations"
			} else {
				m.Section = ""
			}
		}
	}
	return true
}

func wikiExcerpt(text, term string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	start := 0
	if term != "" {
		lower := strings.ToLower(text)
		if at := strings.Index(lower, term); at >= 0 {
			start = max(0, utf8.RuneCountInString(lower[:at])-35)
		}
	}
	end := min(len(runes), start+160)
	excerpt := string(runes[start:end])
	if start > 0 {
		excerpt = "…" + excerpt
	}
	if end < len(runes) {
		excerpt += "…"
	}
	return excerpt
}
