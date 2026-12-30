package main

import (
	"database/sql"
	"errors"
	"io/fs"
	"regexp"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/pocketbase/pocketbase/core"
)

var mcpRequestKey = regexp.MustCompile(`^[A-Za-z0-9_-]{8,80}$`)

type mcpRun struct {
	ID                                      string
	Environment, Asset, Requested, Finished string
	Outcome                                 string
	Collectors, Changes, Failures, Skipped  []string
	Evidence                                map[string]string
	token                                   *auth.TokenInfo
}

type mcpRunInput struct {
	Environment    string   `json:"environment"`
	Asset          string   `json:"asset,omitempty" jsonschema:"Optional published wiki asset the collectors must be attached to"`
	CollectorIDs   []string `json:"collector_ids" jsonschema:"One to twenty explicit collector IDs returned by dartex_list_collectors"`
	IdempotencyKey string   `json:"idempotency_key" jsonschema:"A unique key for this requested action; reuse the same key if retrying"`
}

type mcpRunLookup struct {
	RunID string `json:"run_id"`
}

type mcpRunResult struct {
	ID          string   `json:"run_id"`
	Environment string   `json:"environment"`
	Asset       string   `json:"asset,omitempty"`
	Outcome     string   `json:"outcome"`
	Requested   string   `json:"requested_at"`
	Finished    string   `json:"finished_at,omitempty"`
	Collectors  []string `json:"collector_ids"`
	Changes     []string `json:"changed_source_ids,omitempty"`
	Failures    []string `json:"failed_source_ids,omitempty"`
	Skipped     []string `json:"skipped_source_ids,omitempty"`
	Publication string   `json:"publication"`
	Revision    string   `json:"wiki_revision,omitempty"`
}

func (s *Server) requestMCPRun(token *auth.TokenInfo, _ User, in mcpRunInput) (mcpRunResult, error) {
	var empty mcpRunResult
	if !mcpRequestKey.MatchString(in.IdempotencyKey) || len(in.CollectorIDs) == 0 || len(in.CollectorIDs) > 20 {
		return empty, errors.New("select 1 to 20 collectors and supply an idempotency key of 8 to 80 letters, digits, hyphens or underscores")
	}
	ids := slices.Clone(in.CollectorIDs)
	slices.Sort(ids)
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return empty, errors.New("select each collector once")
	}
	s.Lock()
	defer s.Unlock()
	actor, err := s.mcpActor(token, scopeRun)
	if err != nil {
		return empty, err
	}
	if _, active := s.env(in.Environment); !active || !actor.allows(in.Environment) {
		return empty, fs.ErrNotExist
	}
	key := token.UserID + "/" + in.IdempotencyKey
	existing, err := recordByKey(s.app, mcpRuns, key)
	if err == nil {
		run, err := decodeMCPRun(existing)
		if err != nil {
			return empty, errMCPUnavailable
		}
		if run.Environment != in.Environment || run.Asset != in.Asset || !slices.Equal(run.Collectors, ids) {
			return empty, errors.New("this idempotency key already belongs to a different collection request")
		}
		return s.mcpRunResult(run), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return empty, errMCPUnavailable
	}
	allowed, err := s.mcpSourceIDs(actor, mcpCollectorInput{Environment: in.Environment, Asset: in.Asset})
	if err != nil {
		return empty, err
	}
	jobs := make(map[string]int, len(ids))
	for _, id := range ids {
		if !slices.Contains(allowed, id) {
			return empty, fs.ErrNotExist
		}
		if !s.available(id) || s.state.Registered[id].uploadOnly() {
			return empty, errors.New("a selected collector is paused or requires a host report")
		}
		jobs[id] = s.generation[id]
	}
	if s.running {
		return empty, errors.New("collection is busy")
	}
	run := mcpRun{Environment: in.Environment, Asset: in.Asset, Requested: now(), Outcome: "Running", Collectors: ids, token: token}
	before := s.state.Events
	s.state.record(actor.Name + " · Requested collection through MCP · " + in.Environment)
	err = s.commit(func(tx core.App) error {
		collection, err := tx.FindCollectionByNameOrId(mcpRuns)
		if err != nil {
			return err
		}
		record := core.NewRecord(collection)
		record.Set("key", key)
		if _, err := assignRecord(record, run); err != nil {
			return err
		}
		if err := tx.Save(record); err != nil {
			return err
		}
		run.ID = record.Id
		return nil
	})
	if err != nil {
		s.state.Events = before
		return empty, errMCPUnavailable
	}
	s.running = true
	go s.mapLabRun(jobs, "MCP", "", &run)
	return s.mcpRunResult(run), nil
}

func (s *Server) getMCPRun(_ *auth.TokenInfo, actor User, in mcpRunLookup) (mcpRunResult, error) {
	s.Lock()
	defer s.Unlock()
	record, err := s.app.FindRecordById(mcpRuns, in.RunID)
	if errors.Is(err, sql.ErrNoRows) {
		return mcpRunResult{}, fs.ErrNotExist
	}
	if err != nil {
		return mcpRunResult{}, errMCPUnavailable
	}
	run, err := decodeMCPRun(record)
	if err != nil {
		return mcpRunResult{}, errMCPUnavailable
	}
	if _, active := s.env(run.Environment); !active || !actor.allows(run.Environment) {
		return mcpRunResult{}, fs.ErrNotExist
	}
	return s.mcpRunResult(run), nil
}

func decodeMCPRun(record *core.Record) (mcpRun, error) {
	run := mcpRun{ID: record.Id}
	err := decodeRecord(record, &run)
	return run, err
}

func (s *Server) mcpRunResult(run mcpRun) mcpRunResult {
	out := mcpRunResult{ID: run.ID, Environment: run.Environment, Asset: run.Asset, Outcome: run.Outcome, Requested: run.Requested,
		Finished: run.Finished, Collectors: run.Collectors, Changes: run.Changes, Failures: run.Failures, Skipped: run.Skipped,
		Publication: "not_required"}
	switch run.Outcome {
	case "Running":
		out.Publication = "collecting"
	case "Failed", "Canceled", "Interrupted":
		out.Publication = "unavailable"
	}
	if len(run.Evidence) == 0 {
		return out
	}
	review := s.state.Analysis[run.Environment]
	out.Publication = "published"
	for id, digest := range run.Evidence {
		if review.Published[id] == digest {
			continue
		}
		if review.Last[id] != digest {
			out.Publication = "superseded"
			return out
		}
		out.Publication = "pending"
	}
	if out.Publication == "published" {
		out.Revision = s.state.Revisions[run.Environment]
	}
	return out
}

func (s *Server) finishMCPRun(run *mcpRun, accepted map[string]Observation, outcome string) {
	run.Outcome, run.Finished = outcome, now()
	run.Changes, run.Failures, run.Skipped = nil, nil, nil
	run.Evidence = nil
	for _, id := range run.Collectors {
		item, collected := accepted[id]
		if !collected {
			run.Skipped = append(run.Skipped, id)
		} else if item.Failure != "" {
			run.Failures = append(run.Failures, id)
		}
	}
	if outcome != "Completed" {
		return
	}
	run.Evidence = map[string]string{}
	review := s.state.Analysis[run.Environment]
	for _, id := range s.state.Runs[0].Changes {
		if _, collected := accepted[id]; collected {
			run.Changes = append(run.Changes, id)
			run.Evidence[id] = review.Last[id]
		}
	}
	if len(run.Failures) == len(run.Collectors) {
		run.Outcome = "Failed"
	} else if len(run.Failures) > 0 || len(run.Skipped) > 0 {
		run.Outcome = "Partial"
	}
}

func (run *mcpRun) save(app core.App) error {
	if run == nil {
		return nil
	}
	record, err := app.FindRecordById(mcpRuns, run.ID)
	if err != nil {
		return err
	}
	if _, err := assignRecord(record, *run); err != nil {
		return err
	}
	return app.Save(record)
}

func (s *Server) interruptMCPRuns() error {
	records, err := s.app.FindRecordsByFilter(mcpRuns, "outcome = 'Running'", "", 0, 0)
	if err != nil {
		return err
	}
	for _, record := range records {
		record.Set("outcome", "Interrupted")
		record.Set("finished", now())
		if err := s.app.Save(record); err != nil {
			return err
		}
	}
	return nil
}
