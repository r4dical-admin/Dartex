package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"strings"

	"dartex/internal/wiki"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
)

const maxWikiFile = 8 << 20

type wikiVersion struct {
	ID                           string
	Environment, Parent, Message string
	Files                        map[string]string
}

type wikiBlob struct {
	filename string
	content  []byte
}

type wikiDraft struct {
	wikiVersion
	blobs map[string]wikiBlob
}

func (s *Server) draftWiki(env, message string) (wikiDraft, error) {
	parent := s.state.Revisions[env]
	draft := wikiDraft{
		wikiVersion: wikiVersion{ID: randomKey(), Environment: env, Parent: parent, Message: message, Files: map[string]string{}},
		blobs:       map[string]wikiBlob{},
	}
	if parent != "" {
		revision, err := readWikiVersion(s.app, env, parent)
		if err != nil {
			return wikiDraft{}, err
		}
		maps.Copy(draft.Files, revision.Files)
	}
	return draft, nil
}

func (draft wikiDraft) addFile(name string, content []byte) string {
	key := fmt.Sprintf("%x", sha256.Sum256(content))
	if draft.Files[name] != key {
		draft.Files[name] = key
		draft.blobs[key] = wikiBlob{path.Base(name), content}
	}
	return key
}

func saveWikiRevision(app core.App, draft wikiDraft) error {
	blobs, err := app.FindCollectionByNameOrId(wikiFiles)
	if err != nil {
		return err
	}
	for key, blob := range draft.blobs {
		if _, err := recordByKey(app, wikiFiles, key); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		file, err := filesystem.NewFileFromBytes(blob.content, blob.filename)
		if err != nil {
			return err
		}
		rec := core.NewRecord(blobs)
		rec.Set("key", key)
		rec.Set("data", file)
		if err := app.Save(rec); err != nil {
			return fmt.Errorf("store wiki file: %w", err)
		}
	}
	revisions, err := app.FindCollectionByNameOrId(wikiRevisions)
	if err != nil {
		return err
	}
	rec := core.NewRecord(revisions)
	rec.Set("key", draft.Environment+"/"+draft.ID)
	rec.Set("environment", draft.Environment)
	rec.Set("parent", draft.Parent)
	rec.Set("message", draft.Message)
	rec.Set("files", draft.Files)
	return app.Save(rec)
}

func readWikiVersion(app core.App, env, id string) (wikiVersion, error) {
	rec, err := recordByKey(app, wikiRevisions, env+"/"+id)
	if err != nil {
		return wikiVersion{}, err
	}
	result := wikiVersion{ID: id}
	err = decodeRecord(rec, &result)
	return result, err
}

func (s *Server) wikiHistory(env, id string) ([]wikiVersion, error) {
	var history []wikiVersion
	for len(history) < 60 && id != "" {
		revision, err := readWikiVersion(s.app, env, id)
		if err != nil {
			return nil, err
		}
		history = append(history, revision)
		id = revision.Parent
	}
	return history, nil
}

func (s *Server) readWikiFile(version wikiVersion, name string) ([]byte, error) {
	key, ok := version.Files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	rec, err := recordByKey(s.app, wikiFiles, key)
	if err != nil {
		return nil, err
	}
	storage, err := s.app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	defer storage.Close()
	reader, err := storage.GetReader(rec.BaseFilesPath() + "/" + rec.GetString("data"))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, maxWikiFile+1))
}

func (s *Server) wikiTree(version wikiVersion) (wiki.Snapshot, error) {
	raw, err := s.readWikiFile(version, "wiki.json")
	if err != nil {
		return wiki.Snapshot{}, err
	}
	var tree wiki.Snapshot
	err = json.Unmarshal(raw, &tree)
	return tree, err
}

func wikiRevisionText(history []wikiVersion) string {
	var out strings.Builder
	for _, version := range history {
		fmt.Fprintln(&out, version.ID, version.Message)
	}
	return strings.TrimSuffix(out.String(), "\n")
}
