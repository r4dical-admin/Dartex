package main

import (
	"dartex/internal/wiki"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxWikiMarkdown = 128 << 10

func (dir wikiDir) read(rev, file string) ([]byte, error) {
	cmd := exec.Command("git", "show", rev+":"+file)
	cmd.Dir = string(dir)
	return cmd.Output()
}

func (dir wikiDir) tree(rev string) (wiki.Snapshot, error) {
	raw, err := dir.read(rev, "wiki.json")
	if err != nil {
		return wiki.Snapshot{}, err
	}
	var tree wiki.Snapshot
	err = json.Unmarshal(raw, &tree)
	return tree, err
}

func wikiPageFile(id string) string {
	if id == "overview" {
		return "index.md"
	}
	return id + ".md"
}

func editFile(id string) string {
	return "edits/" + wikiPageFile(id)
}

func (s *Server) editWiki(w http.ResponseWriter, r *http.Request) {
	// JSON encoding can expand literal characters in the Markdown.
	var input struct {
		Environment, Page, Revision, Markdown string
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*maxWikiMarkdown+1024))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || !utf8.ValidString(input.Markdown) ||
		len(input.Markdown) > maxWikiMarkdown || strings.TrimSpace(input.Markdown) == "" {
		http.Error(w, "Enter Markdown between 1 byte and 128 KiB.", http.StatusBadRequest)
		return
	}

	s.Lock()
	defer s.Unlock()
	var dir wikiDir
	for _, env := range s.environments {
		if env.ID == input.Environment {
			dir = wikiFor(env)
			break
		}
	}
	if dir == "" || !s.canUse(r, input.Environment) {
		http.NotFound(w, r)
		return
	}
	rev := s.state.Revisions[input.Environment]
	if rev == "" || rev != input.Revision {
		http.Error(w, "The wiki has a newer revision. Open the latest page before applying your changes.", http.StatusConflict)
		return
	}
	tree, err := dir.tree(rev)
	page, found := tree.Pages[input.Page]
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	file := editFile(page.ID)
	collected, err := dir.read(rev, wikiPageFile(page.ID))
	if err != nil {
		http.Error(w, "The wiki page is unavailable.", http.StatusServiceUnavailable)
		return
	}
	previous, err := dir.read(rev, file)
	edited := err == nil
	if !edited {
		previous = collected
	}
	response := struct{ Revision string }{rev}
	if string(previous) == input.Markdown {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
		return
	}

	head, err := dir.git("rev-parse", "HEAD")
	if err != nil || head != rev {
		http.Error(w, "The wiki repository is out of sync.", http.StatusConflict)
		return
	}
	restore := edited && string(collected) == input.Markdown
	next, err := dir.commitMarkdown(rev, file, input.Markdown, "Edit wiki page "+page.ID+" "+now(), restore)
	if err != nil {
		http.Error(w, "Could not commit the wiki edit.", http.StatusServiceUnavailable)
		return
	}
	previousLab, previousEvents := s.state.Revision, s.state.Events
	s.state.Revisions[input.Environment] = next
	s.state.Revision = s.state.Revisions["lab"]
	s.state.record("Edited wiki page · " + tree.Environment.Name + " / " + page.Title)
	if err := s.save(); err != nil {
		s.state.Revisions[input.Environment] = rev
		s.state.Revision = previousLab
		s.state.Events = previousEvents
		if _, rollbackErr := dir.git("update-ref", "HEAD", rev, next); rollbackErr == nil {
			dir.restoreEdit(rev, file)
		}
		http.Error(w, "Could not persist the wiki edit.", http.StatusServiceUnavailable)
		return
	}
	response.Revision = next
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (dir wikiDir) commitMarkdown(rev, file, markdown, message string, restore bool) (string, error) {
	var err error
	if restore {
		_, err = dir.git("rm", "--", file)
	} else if err = dir.writeEdit(file, markdown); err == nil {
		_, err = dir.git("add", "--", file)
	}
	if err != nil {
		dir.restoreEdit(rev, file)
		return "", err
	}
	if _, err := dir.git("-c", "user.name=Dartex Operator", "-c", "user.email=operator@dartex.invalid", "commit", "-q", "--only", "-m", message, "--", file); err != nil {
		dir.restoreEdit(rev, file)
		return "", err
	}
	return dir.git("rev-parse", "HEAD")
}

func (dir wikiDir) writeEdit(file, markdown string) error {
	full := filepath.Join(string(dir), file)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		return err
	}
	staged, err := os.CreateTemp(filepath.Dir(full), ".wiki-edit-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	_, writeErr := staged.WriteString(markdown)
	if err := errors.Join(writeErr, staged.Close()); err != nil {
		return err
	}
	return os.Rename(staged.Name(), full)
}

func (dir wikiDir) restoreEdit(rev, file string) {
	if _, err := dir.read(rev, file); err == nil {
		dir.git("restore", "--source="+rev, "--staged", "--worktree", "--", file)
		return
	}
	dir.git("rm", "--cached", "-f", "--ignore-unmatch", "--", file)
	os.Remove(filepath.Join(string(dir), file))
}
