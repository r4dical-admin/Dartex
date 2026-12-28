package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pocketbase/pocketbase/core"
)

var gitObjectID = regexp.MustCompile("^(?:[a-f0-9]{40}|[a-f0-9]{64})$")

// Read only the published ancestry referenced by the old state. The old
// repository and SQLite row are left in place for backup and rollback.
func (s *Server) importLegacy(tx core.App) error {
	if err := importAccounts(tx, s.state.Users); err != nil {
		return fmt.Errorf("import accounts: %w", err)
	}
	archived := make(map[string]string)
	for env, head := range s.state.Revisions {
		if head == "" {
			continue
		}
		if !gitObjectID.MatchString(head) {
			return fmt.Errorf("invalid legacy revision for %s", env)
		}
		dir := filepath.Join(s.app.DataDir(), "..", "wiki")
		switch env {
		case "lab":
		case "preview":
			dir += "-preview"
		default:
			return fmt.Errorf("unknown legacy wiki environment %q", env)
		}
		if err := importWiki(tx, dir, env, head, archived); err != nil {
			return fmt.Errorf("import %s wiki: %w", env, err)
		}
	}
	return nil
}

func importWiki(app core.App, dir, env, head string, archived map[string]string) error {
	git := func(args ...string) ([]byte, error) {
		command := exec.Command("git", append([]string{"-C", dir}, args...)...)
		return command.Output()
	}
	list, err := git("rev-list", "--first-parent", "--reverse", head)
	if err != nil {
		return err
	}
	parent := ""
	for _, id := range strings.Fields(string(list)) {
		title, err := git("show", "-s", "--format=%s", id)
		if err != nil {
			return err
		}
		entries, err := git("ls-tree", "--full-tree", "-r", "-z", id)
		if err != nil {
			return err
		}
		draft := wikiDraft{
			wikiVersion: wikiVersion{ID: id, Environment: env, Parent: parent, Message: strings.TrimSpace(string(title)), Files: map[string]string{}},
			blobs:       map[string]wikiBlob{},
		}
		for _, entry := range bytes.Split(entries, []byte{0}) {
			meta, name, ok := strings.Cut(string(entry), "\t")
			if !ok || (name != "wiki.json" && !strings.HasSuffix(name, ".md")) {
				continue
			}
			parts := strings.Fields(meta)
			if len(parts) != 3 || parts[1] != "blob" || parts[0] == "120000" {
				continue
			}
			oid := parts[2]
			if key, ok := archived[oid]; ok {
				draft.Files[name] = key
				continue
			}
			content, err := git("cat-file", "blob", oid)
			if err != nil {
				return err
			}
			archived[oid] = draft.addFile(name, content)
		}
		if err := saveWikiRevision(app, draft); err != nil {
			return err
		}
		parent = id
	}
	return nil
}
