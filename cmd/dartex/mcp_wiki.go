package main

import (
	"errors"
	"io/fs"
	"net/url"
	"slices"
	"sort"
	"strings"

	"dartex/internal/wiki"
	"github.com/modelcontextprotocol/go-sdk/auth"
)

var errMCPUnavailable = errors.New("Dartex evidence is temporarily unavailable")

type mcpEnvironment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Revision    string `json:"revision"`
	Link        string `json:"wiki_link"`
}

type mcpEnvironmentsResult struct {
	Environments []mcpEnvironment `json:"environments"`
}

func (s *Server) mcpEnvironments(_ *auth.TokenInfo, actor User, _ struct{}) (mcpEnvironmentsResult, error) {
	s.Lock()
	defer s.Unlock()
	out := mcpEnvironmentsResult{Environments: []mcpEnvironment{}}
	for _, env := range s.visibleEnvironments(actor) {
		rev := s.state.Revisions[env.ID]
		out.Environments = append(out.Environments, mcpEnvironment{env.ID, env.Name, env.Description, rev, mcpWikiLink(env.ID, "overview", "")})
	}
	return out, nil
}

type mcpSearchInput struct {
	Query       string `json:"query" jsonschema:"Case-insensitive keywords to find in the published wiki"`
	Environment string `json:"environment,omitempty" jsonschema:"Optional environment ID to restrict search"`
	Offset      int    `json:"offset,omitempty" jsonschema:"Next offset from a previous search response"`
	Limit       int    `json:"limit,omitempty" jsonschema:"Maximum matches from 1 to 100; defaults to 25"`
}

type mcpSearchHit struct {
	Environment string `json:"environment"`
	Name        string `json:"environment_name"`
	Asset       string `json:"asset"`
	Title       string `json:"title"`
	Snippet     string `json:"snippet"`
	Revision    string `json:"revision"`
	Link        string `json:"wiki_link"`
}

type mcpSearchResult struct {
	Matches    []mcpSearchHit `json:"matches"`
	Total      int            `json:"total"`
	NextOffset *int           `json:"next_offset,omitempty"`
}

func (s *Server) mcpSearch(_ *auth.TokenInfo, actor User, in mcpSearchInput) (mcpSearchResult, error) {
	out := mcpSearchResult{Matches: []mcpSearchHit{}}
	if in.Limit < 0 || in.Limit > 100 || in.Offset < 0 {
		return out, errors.New("use a nonnegative offset and a limit of 1 to 100")
	}
	limit := in.Limit
	if limit == 0 {
		limit = 25
	}
	matches, err := s.wikiMatches(actor, in.Query, in.Environment, "")
	if errors.Is(err, errWikiSearchInput) || errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	if err != nil {
		return out, errMCPUnavailable
	}
	out.Total = len(matches)
	start := min(in.Offset, out.Total)
	end := min(start+limit, out.Total)
	for _, hit := range matches[start:end] {
		link := mcpWikiLink(hit.Environment, hit.Page, hit.Revision)
		if hit.Section != "" {
			link += "&section=" + url.QueryEscape(hit.Section)
		}
		out.Matches = append(out.Matches, mcpSearchHit{hit.Environment, hit.Name, hit.Page, hit.Title, hit.Snippet, hit.Revision, link})
	}
	if end < out.Total {
		out.NextOffset = &end
	}
	return out, nil
}

type mcpAssetInput struct {
	Environment string `json:"environment"`
	Asset       string `json:"asset" jsonschema:"Wiki page ID, such as services/reports or overview"`
	Revision    string `json:"revision,omitempty" jsonschema:"Published wiki revision; defaults to latest"`
}

type mcpParentEvidence struct {
	Asset string          `json:"asset"`
	Title string          `json:"title"`
	Facts []wiki.Evidence `json:"facts"`
	Link  string          `json:"wiki_link"`
}

type mcpAssetResult struct {
	Environment string              `json:"environment"`
	Revision    string              `json:"revision"`
	Published   string              `json:"published_at,omitempty"`
	Link        string              `json:"wiki_link"`
	Page        *wiki.Page          `json:"page,omitempty"`
	Markdown    string              `json:"markdown,omitempty"`
	Inherited   []mcpParentEvidence `json:"inherited,omitempty"`
	Sources     []wiki.Source       `json:"sources,omitempty"`
}

func (s *Server) mcpAsset(_ *auth.TokenInfo, actor User, in mcpAssetInput) (mcpAssetResult, error) {
	out := mcpAssetResult{}
	s.Lock()
	_, active := s.env(in.Environment)
	latest := s.state.Revisions[in.Environment]
	s.Unlock()
	if !active || !actor.allows(in.Environment) || latest == "" {
		return out, fs.ErrNotExist
	}
	version, err := s.searchWikiVersion(in.Environment, latest, in.Revision)
	if errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	if err != nil {
		return out, errMCPUnavailable
	}
	out = mcpAssetResult{Environment: in.Environment, Revision: version.ID, Link: mcpWikiLink(in.Environment, in.Asset, version.ID)}
	tree, err := s.wikiTree(version)
	if errors.Is(err, fs.ErrNotExist) && in.Asset == "overview" {
		legacy, err := s.readWikiFile(version, "index.md")
		if err != nil {
			return out, errMCPUnavailable
		}
		out.Markdown = string(legacy)
		return out, nil
	}
	if err != nil {
		return out, errMCPUnavailable
	}
	page, ok := tree.Pages[in.Asset]
	if !ok {
		return out, fs.ErrNotExist
	}
	out.Page, out.Published = &page, tree.Published
	if _, edited := version.Files[editFile(page.ID)]; edited {
		markdown, err := s.readWikiFile(version, editFile(page.ID))
		if err != nil {
			return out, errMCPUnavailable
		}
		out.Markdown = string(markdown)
	}
	sourceIDs := map[string]bool{}
	addSources := func(facts []wiki.Evidence) {
		for _, fact := range facts {
			sourceIDs[fact.Source] = true
		}
	}
	addSources(page.Facts)
	for _, parent := range tree.Inherited(page.ID) {
		out.Inherited = append(out.Inherited, mcpParentEvidence{parent.ID, parent.Title, parent.Facts,
			mcpWikiLink(in.Environment, parent.ID, version.ID)})
		addSources(parent.Facts)
	}
	for _, sourceID := range tree.SourceIDs() {
		if sourceIDs[sourceID] || page.ID == "overview" {
			out.Sources = append(out.Sources, tree.Sources[sourceID])
		}
	}
	return out, nil
}

func mcpWikiLink(env, asset, rev string) string {
	href := "/#wiki/" + url.PathEscape(env)
	if asset != "overview" {
		parts := strings.Split(asset, "/")
		for i, part := range parts {
			parts[i] = url.PathEscape(part)
		}
		href += "/" + strings.Join(parts, "/")
	}
	if rev != "" {
		href += "?rev=" + url.QueryEscape(rev)
	}
	return href
}

type mcpCollectorInput struct {
	Environment string `json:"environment"`
	Asset       string `json:"asset,omitempty" jsonschema:"Optional published wiki asset ID; omit to list collectors including sources awaiting their first report"`
}

type mcpCollector struct {
	ID          string `json:"id"`
	Plugin      string `json:"plugin"`
	Target      string `json:"target"`
	Delivery    string `json:"delivery"`
	Enabled     bool   `json:"enabled"`
	LastSuccess string `json:"last_success,omitempty"`
	NeedsCheck  bool   `json:"needs_refresh"`
	Failure     string `json:"failure,omitempty"`
}

type mcpCollectorsResult struct {
	Collectors []mcpCollector `json:"collectors"`
}

type mcpCoverageResult struct {
	Environment   string         `json:"environment"`
	Revision      string         `json:"published_revision"`
	LastPublished string         `json:"last_published_at,omitempty"`
	ReviewStatus  string         `json:"environment_publication_status"`
	Pending       []string       `json:"pending_source_ids"`
	Collectors    []mcpCollector `json:"collectors"`
}

// The server mutex must be held while resolving source eligibility.
func (s *Server) mcpSourceIDs(actor User, in mcpCollectorInput) ([]string, error) {
	if _, active := s.env(in.Environment); !active || !actor.allows(in.Environment) {
		return nil, fs.ErrNotExist
	}
	var attached map[string]bool
	if in.Asset != "" && in.Asset != "overview" {
		rev := s.state.Revisions[in.Environment]
		if rev == "" {
			return nil, fs.ErrNotExist
		}
		version, err := readWikiVersion(s.app, in.Environment, rev)
		if err != nil {
			return nil, errMCPUnavailable
		}
		tree, err := s.wikiTree(version)
		if err != nil {
			return nil, errMCPUnavailable
		}
		page, ok := tree.Pages[in.Asset]
		if !ok {
			return nil, fs.ErrNotExist
		}
		attached = make(map[string]bool)
		for _, fact := range page.Facts {
			attached[fact.Source] = true
		}
		// A registered asset can have a page before its first successful observation.
		if _, id, ok := strings.Cut(page.ID, "/"); ok {
			attached[id] = true
		}
	}
	var ids []string
	for id := range s.configured {
		if s.state.Sources[id].Environment == in.Environment && (attached == nil || attached[id]) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (s *Server) mcpCollectorRows(ids []string) []mcpCollector {
	rows := make([]mcpCollector, 0, len(ids))
	for _, id := range ids {
		source := s.state.Sources[id]
		delivery := "on_demand"
		if s.state.Registered[id].uploadOnly() {
			delivery = "report"
		}
		rows = append(rows, mcpCollector{id, source.Name, source.Target, delivery, s.available(id),
			source.Observed, source.NeedsRefresh || source.Observed == "", source.Failure})
	}
	return rows
}

func (s *Server) mcpCollectors(_ *auth.TokenInfo, actor User, in mcpCollectorInput) (mcpCollectorsResult, error) {
	s.Lock()
	defer s.Unlock()
	ids, err := s.mcpSourceIDs(actor, in)
	return mcpCollectorsResult{Collectors: s.mcpCollectorRows(ids)}, err
}

func (s *Server) mcpCoverage(_ *auth.TokenInfo, actor User, in mcpCollectorInput) (mcpCoverageResult, error) {
	s.Lock()
	defer s.Unlock()
	ids, err := s.mcpSourceIDs(actor, in)
	if err != nil {
		return mcpCoverageResult{}, err
	}
	review := s.state.Analysis[in.Environment]
	pending := []string{}
	for _, id := range review.Pending {
		if slices.Contains(ids, id) {
			pending = append(pending, id)
		}
	}
	return mcpCoverageResult{in.Environment, s.state.Revisions[in.Environment], review.LastPublication,
		review.Status, pending, s.mcpCollectorRows(ids)}, nil
}
