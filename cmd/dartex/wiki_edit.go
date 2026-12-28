package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxWikiMarkdown = 128 << 10

func wikiPageFile(id string) string {
	if id == "overview" {
		return "index.md"
	}
	return id + ".md"
}

func editFile(id string) string { return "edits/" + wikiPageFile(id) }

func (s *Server) editWiki(w http.ResponseWriter, r *http.Request) {
	var input struct{ Environment, Page, Revision, Markdown string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*maxWikiMarkdown+1024))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || !utf8.ValidString(input.Markdown) ||
		len(input.Markdown) > maxWikiMarkdown || strings.TrimSpace(input.Markdown) == "" {
		http.Error(w, "Enter Markdown between 1 byte and 128 KiB.", http.StatusBadRequest)
		return
	}

	s.Lock()
	defer s.Unlock()
	actor := s.actor(r)
	if _, exists := s.env(input.Environment); !exists || !actor.allows(input.Environment) {
		http.NotFound(w, r)
		return
	}
	if actor.Role != "admin" && actor.Role != "operator" && actor.Role != "editor" {
		http.Error(w, "Permission denied.", http.StatusForbidden)
		return
	}
	rev := s.state.Revisions[input.Environment]
	if rev == "" || rev != input.Revision {
		http.Error(w, "The wiki has a newer revision. Open the latest page before applying your changes.", http.StatusConflict)
		return
	}
	version, err := readWikiVersion(s.app, input.Environment, rev)
	if err != nil {
		http.Error(w, "The wiki revision is unavailable.", http.StatusServiceUnavailable)
		return
	}
	tree, err := s.wikiTree(version)
	page, found := tree.Pages[input.Page]
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	file := editFile(page.ID)
	collected, err := s.readWikiFile(version, wikiPageFile(page.ID))
	if err != nil {
		http.Error(w, "The wiki page is unavailable.", http.StatusServiceUnavailable)
		return
	}
	previous, err := s.readWikiFile(version, file)
	if errors.Is(err, fs.ErrNotExist) {
		previous = collected
	} else if err != nil {
		http.Error(w, "The wiki edit is unavailable.", http.StatusServiceUnavailable)
		return
	}
	if string(previous) == input.Markdown {
		jsonReply(w, struct{ Revision string }{rev})
		return
	}
	draft, err := s.draftWiki(input.Environment, "Edit wiki page "+page.ID+" "+now())
	if err != nil {
		http.Error(w, "The wiki revision is unavailable.", http.StatusServiceUnavailable)
		return
	}
	if string(collected) == input.Markdown {
		delete(draft.Files, file)
	} else {
		draft.addFile(file, []byte(input.Markdown))
	}
	s.wikiDrafts = append(s.wikiDrafts, draft)

	previousLab, previousEvents := s.state.Revision, s.state.Events
	s.state.Revisions[input.Environment] = draft.ID
	s.state.Revision = s.state.Revisions["lab"]
	s.state.record("Edited wiki page · " + tree.Environment.Name + " / " + page.Title)
	if err := s.save(); err != nil {
		s.state.Revisions[input.Environment] = rev
		s.state.Revision = previousLab
		s.state.Events = previousEvents
		http.Error(w, "Could not persist the wiki edit.", http.StatusServiceUnavailable)
		return
	}
	jsonReply(w, struct{ Revision string }{draft.ID})
}
