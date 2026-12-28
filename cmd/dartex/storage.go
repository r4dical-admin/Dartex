package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"dartex/internal/lab"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

const localWorkspace = "local"

type workspaceRecord struct {
	Enabled, Stopped          bool
	LastRun, Access, Incident string
}

type environmentRecord struct {
	Name, Description, Revision, Updated string
}

type pluginRecord struct{ Enabled bool }

type records struct {
	collection string
	values     map[string]any
}

func keyedRecords[T any](collection string, values map[string]T) records {
	set := records{collection: collection, values: make(map[string]any, len(values))}
	for key, value := range values {
		set.values[key] = value
	}
	return set
}

func historyRecords[T any](collection string, list []T, key func(T) string) records {
	set := records{collection: collection, values: make(map[string]any, len(list))}
	for _, value := range list {
		set.values[key(value)] = value
	}
	return set
}

func (s *Server) save() error { return s.commit(nil) }

func (s *Server) commit(extra func(core.App) error) error {
	drafts := s.wikiDrafts
	s.wikiDrafts = nil
	state := s.state
	catalog := map[string]environmentRecord{}
	available, _ := lab.Registry(true)
	for _, env := range available {
		if env.ID == "lab" || s.configured["preview-nginx"] || state.Revisions[env.ID] != "" || state.Updated[env.ID] != "" {
			catalog[env.ID] = environmentRecord{env.Name, env.Description, state.Revisions[env.ID], state.Updated[env.ID]}
		}
	}
	switches := make(map[string]pluginRecord, len(state.Plugins))
	for id, enabled := range state.Plugins {
		switches[id] = pluginRecord{enabled}
	}
	sets := []records{
		keyedRecords(workspaces, map[string]workspaceRecord{localWorkspace: {state.Enabled, state.Stopped, state.LastRun, state.Access, state.Incident}}),
		keyedRecords(environments, catalog),
		keyedRecords(plugins, switches),
		keyedRecords(sources, state.Sources),
		keyedRecords(registrations, state.Registered),
		keyedRecords(schedules, state.Schedules),
		keyedRecords(reviews, state.Analysis),
		keyedRecords(endpoints, state.Endpoints),
		historyRecords(runs, state.Runs, func(r Run) string { return r.At + "/" + r.Environment + "/" + r.Trigger }),
		historyRecords(events, state.Events, func(e Event) string { return e.At + "/" + e.Detail }),
	}
	return s.app.RunInTransaction(func(tx core.App) error {
		if extra != nil {
			if err := extra(tx); err != nil {
				return err
			}
		}
		for _, draft := range drafts {
			if err := saveWikiRevision(tx, draft); err != nil {
				return err
			}
		}
		for _, set := range sets {
			if err := set.sync(tx); err != nil {
				return fmt.Errorf("save %s: %w", set.collection, err)
			}
		}
		return nil
	})
}

// Synchronize changed rows only. A run's observations, history, schedule and
// published revision pointer move together in one PocketBase transaction.
func (set records) sync(app core.App) error {
	collection, err := app.FindCollectionByNameOrId(set.collection)
	if err != nil {
		return err
	}
	existing, err := app.FindAllRecords(collection)
	if err != nil {
		return err
	}
	byKey := make(map[string]*core.Record, len(existing))
	for _, rec := range existing {
		byKey[rec.GetString("key")] = rec
	}
	for key, value := range set.values {
		rec, found := byKey[key]
		if !found {
			rec = core.NewRecord(collection)
			rec.Set("key", key)
		}
		dirty, err := assignRecord(rec, value)
		if err != nil {
			return err
		}
		if dirty || !found {
			if err := app.Save(rec); err != nil {
				return err
			}
		}
	}
	for key, rec := range byKey {
		if _, keep := set.values[key]; !keep {
			if err := app.Delete(rec); err != nil {
				return err
			}
		}
	}
	return nil
}

func assignRecord(rec *core.Record, value any) (bool, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return false, err
	}
	changed := false
	for _, field := range rec.Collection().Fields {
		name := field.GetName()
		if name == "id" || name == "key" {
			continue
		}
		for key, raw := range fields {
			if strings.ToLower(key) != name {
				continue
			}
			if _, ok := field.(*core.DateField); ok {
				var timestamp time.Time
				if err := json.Unmarshal(raw, &timestamp); err != nil {
					return false, err
				}
				timestamp = timestamp.UTC().Truncate(time.Millisecond)
				if !timestamp.Equal(rec.GetDateTime(name).Time()) {
					rec.Set(name, timestamp)
					changed = true
				}
				break
			}
			old, err := json.Marshal(rec.Get(name))
			if err != nil {
				return false, err
			}
			if string(old) == string(raw) {
				break
			}
			if _, ok := field.(*core.JSONField); ok {
				rec.Set(name, string(raw))
			} else {
				var scalar any
				if err := json.Unmarshal(raw, &scalar); err != nil {
					return false, err
				}
				rec.Set(name, scalar)
			}
			changed = true
			break
		}
	}
	return changed, nil
}

func decodeRecord(rec *core.Record, target any) error {
	fields := make(map[string]any)
	for _, field := range rec.Collection().Fields {
		name := field.GetName()
		if name != "id" && name != "key" {
			if _, ok := field.(*core.DateField); ok {
				fields[name] = rec.GetDateTime(name).Time()
			} else {
				fields[name] = rec.Get(name)
			}
		}
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func recordByKey(app core.App, collection, key string) (*core.Record, error) {
	return app.FindFirstRecordByFilter(collection, "key = {:key}", dbx.Params{"key": key})
}

func loadMap[T any](app core.App, collection string) (map[string]T, error) {
	list, err := app.FindAllRecords(collection)
	if err != nil {
		return nil, err
	}
	values := make(map[string]T, len(list))
	for _, rec := range list {
		var value T
		if err := decodeRecord(rec, &value); err != nil {
			return nil, fmt.Errorf("read %s: %w", collection, err)
		}
		values[rec.GetString("key")] = value
	}
	return values, nil
}

func loadHistory[T any](app core.App, collection string, limit int) ([]T, error) {
	list, err := app.FindRecordsByFilter(collection, "", "-at,-id", limit, 0)
	if err != nil {
		return nil, err
	}
	values := make([]T, len(list))
	for i, rec := range list {
		if err := decodeRecord(rec, &values[i]); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func (s *Server) restoreRecords() (bool, error) {
	app := s.app
	workspace, err := recordByKey(app, workspaces, localWorkspace)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var settings workspaceRecord
	if err := decodeRecord(workspace, &settings); err != nil {
		return false, err
	}
	state := State{Enabled: settings.Enabled, Stopped: settings.Stopped, LastRun: settings.LastRun, Access: settings.Access, Incident: settings.Incident}
	catalog, err := loadMap[environmentRecord](app, environments)
	if err != nil {
		return false, err
	}
	state.Revisions = map[string]string{}
	state.Updated = map[string]string{}
	for id, env := range catalog {
		state.Revisions[id] = env.Revision
		state.Updated[id] = env.Updated
	}
	state.Revision = state.Revisions["lab"]
	switches, err := loadMap[pluginRecord](app, plugins)
	if err != nil {
		return false, err
	}
	state.Plugins = map[string]bool{}
	for id, plugin := range switches {
		state.Plugins[id] = plugin.Enabled
	}
	if state.Sources, err = loadMap[Observation](app, sources); err != nil {
		return false, err
	}
	for id, source := range state.Sources {
		source.ID = id
		state.Sources[id] = source
	}
	if state.Registered, err = loadMap[Registration](app, registrations); err != nil {
		return false, err
	}
	if state.Schedules, err = loadMap[Schedule](app, schedules); err != nil {
		return false, err
	}
	if state.Analysis, err = loadMap[Analysis](app, reviews); err != nil {
		return false, err
	}
	if state.Endpoints, err = loadMap[Endpoint](app, endpoints); err != nil {
		return false, err
	}
	if state.Runs, err = loadHistory[Run](app, runs, 100); err != nil {
		return false, err
	}
	if state.Events, err = loadHistory[Event](app, events, 200); err != nil {
		return false, err
	}
	if state.Users, err = loadUsers(app); err != nil {
		return false, err
	}
	s.state = state
	return true, nil
}

func (s *Server) readLegacyState() error {
	var exists int
	err := s.app.DB().NewQuery("SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='dartex_state')").Row(&exists)
	if err != nil || exists == 0 {
		return err
	}
	var body string
	err = s.app.DB().NewQuery("SELECT body FROM dartex_state WHERE id=1").Row(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(body), &s.state); err != nil {
		return err
	}
	if s.state.Sources == nil {
		s.state.Sources = map[string]Observation{}
	}
	if len(s.state.Runs) > 100 {
		s.state.Runs = slices.Clone(s.state.Runs[:100])
	}
	if len(s.state.Events) > 200 {
		s.state.Events = slices.Clone(s.state.Events[:200])
	}
	return nil
}
