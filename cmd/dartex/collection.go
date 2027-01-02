package main

import (
	"crypto/sha256"
	"dartex/internal/lab"
	"dartex/internal/wiki"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/tools/types"
)

type Collection struct {
	Schedules  map[string]Schedule
	Analysis   map[string]Analysis
	Endpoints  map[string]Endpoint
	Registered map[string]Registration
	Runs       []Run
	Users      map[string]User
}

type Schedule struct {
	Environment   string
	Minutes       int
	Enabled       bool
	Instances     []string
	Next          time.Time
	Last, Outcome string
}

type Analysis struct {
	Last, Published, PublishedText                          map[string]string
	Pending                                                 []string
	Status, LastAttempt, LastPublication, Summary, FollowUp string
	RetryAt                                                 time.Time
	Attempts                                                int
	AlertingPending                                         bool
	AlertingStatus                                          string
}

type Run struct {
	At, Environment, Trigger, Outcome string
	Changes, Failures                 []string
	Revision                          string
}

func (s *Server) initCollection() {
	c := &s.state.Collection
	if c.Analysis == nil {
		c.Analysis = map[string]Analysis{}
	}
	if c.Schedules == nil {
		c.Schedules = map[string]Schedule{}
	}
	if c.Endpoints == nil {
		c.Endpoints = map[string]Endpoint{}
	}
	if c.Registered == nil {
		c.Registered = map[string]Registration{}
	}
	if c.Users == nil {
		c.Users = map[string]User{}
	}
	s.syncRegistrations()
	for _, env := range s.environments {
		a, known := c.Analysis[env.ID]
		if !known && s.state.Revisions[env.ID] != "" {
			// Existing installations already published their most recent readings.
			a.Last = s.fingerprints(env.ID)
			a.Published = a.Last
			a.PublishedText = map[string]string{}
			for key := range a.Last {
				a.PublishedText[key] = s.describe(key)
			}
			a.LastPublication = s.state.Updated[env.ID]
			a.Status = "Up to date"
			c.Analysis[env.ID] = a
		}
		sch := c.Schedules[env.ID]
		if sch.Outcome == "Running" {
			sch.Outcome = "Interrupted"
			sch.Next = time.Now().UTC()
			c.Schedules[env.ID] = sch
		}
	}
}

func (s *Server) env(id string) (lab.Environment, bool) {
	for _, e := range s.environments {
		if id == e.ID {
			return e, true
		}
	}
	return lab.Environment{}, false
}

// Exclude transport timestamps, attempt counters and ordering noise.
func (s *Server) fingerprints(env string) map[string]string {
	values := map[string]string{}
	for id := range s.configured {
		o := s.state.Sources[id]
		if o.Environment != env {
			continue
		}
		if _, custom := s.state.Registered[id]; custom && o.Observed == "" && o.Failure == "" {
			continue
		}
		result := o.Result
		result.Facts = slices.Clone(result.Facts)
		sort.Slice(result.Facts, func(i, j int) bool {
			a, b := result.Facts[i], result.Facts[j]
			left, _ := json.Marshal(a)
			right, _ := json.Marshal(b)
			return string(left) < string(right)
		})
		data, _ := json.Marshal([]any{o.Target, o.PluginID, result, o.Failure, o.NeedsRefresh, s.available(id), o.Observed != ""})
		values[id] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	if env == "lab" {
		values["access"] = s.state.Access
	}
	return values
}

func differences(base, next map[string]string) []string {
	var changed []string
	for id, digest := range next {
		if base[id] != digest {
			changed = append(changed, id)
		}
	}
	for id := range base {
		if _, ok := next[id]; !ok {
			changed = append(changed, id)
		}
	}
	sort.Strings(changed)
	return changed
}

func (s *Server) addRun(run Run) {
	s.state.Runs = append([]Run{run}, s.state.Runs...)
	if len(s.state.Runs) > 100 {
		s.state.Runs = s.state.Runs[:100]
	}
}

func (s *Server) complete(env lab.Environment, trigger string, failures []string) error {
	id := env.ID
	current := s.fingerprints(id)
	a := s.state.Analysis[id]
	changes := differences(a.Last, current)
	a.Last = current
	a.Pending = differences(a.Published, current)
	run := Run{At: s.state.LastRun, Environment: id, Trigger: trigger, Changes: changes, Failures: failures}
	s.state.Updated[id] = run.At
	run.Outcome = "Unchanged"
	if len(changes) > 0 {
		run.Outcome = "Changed"
		a.Attempts = 0
		a.RetryAt = time.Time{}
	}
	if len(failures) > 0 {
		run.Outcome += " · partial"
	}
	if len(a.Pending) == 0 {
		a.Status = "Up to date"
		a.RetryAt = time.Time{}
	} else {
		if a.Attempts == 0 {
			a.Status = "Analysis pending"
		}
		// Only the original, unconfigured manual lab exercise can render fixtures offline.
		synthetic := (id == "lab" || id == "preview") && trigger == "Manual" && len(s.state.Users) == 0 && len(s.state.Registered) == 0 && s.state.Schedules[id].Minutes == 0 &&
			s.state.Endpoints[id].URL == "" && len(s.state.Analysis[id].Pending) == 0 && a.Summary == ""
		if synthetic {
			if err := s.publishAnalyzed(env, &a, "", "", nil); err != nil {
				return err
			}
			run.Revision = s.state.Revisions[id]
		}
	}
	s.state.Analysis[id] = a
	s.addRun(run)
	return nil
}

func (s *Server) publishAnalyzed(env lab.Environment, a *Analysis, summary, follow string, alerts map[string]wiki.AlertingReview) error {
	rev, err := s.publish(env, summary, alerts)
	if err != nil {
		return err
	}
	s.state.Revisions[env.ID] = rev
	s.state.Revision = s.state.Revisions["lab"]
	a.LastPublication = now()
	a.Published = a.Last
	a.PublishedText = map[string]string{}
	for key := range a.Last {
		a.PublishedText[key] = s.describe(key)
	}
	a.Pending = nil
	a.Status = "Up to date"
	a.Summary = summary
	a.FollowUp = follow
	a.Attempts = 0
	a.RetryAt = time.Time{}
	a.AlertingPending = false
	a.AlertingStatus = alertingStatus(alerts)
	return nil
}

func (s *Server) scheduledJobs(sch Schedule) map[string]int {
	jobs := s.jobs()
	for id := range jobs {
		if s.state.Sources[id].Environment != sch.Environment || (len(sch.Instances) > 0 && !slices.Contains(sch.Instances, id)) {
			delete(jobs, id)
		}
	}
	return jobs
}

func (s *Server) startSchedule(id string, at time.Time, trigger string) error {
	sch, ok := s.state.Schedules[id]
	if !ok || !sch.Enabled || s.running || s.state.Stopped || !s.state.Enabled {
		return errors.New("Schedule paused or collection busy")
	}
	before := sch
	jobs := s.scheduledJobs(sch)
	sch.Last = at.Format(time.RFC3339Nano)
	if trigger == "Scheduled" || !sch.Next.After(at) {
		sch.Next = at.Add(time.Duration(sch.Minutes) * time.Minute)
	}
	sch.Outcome = "Running"
	if len(jobs) == 0 {
		sch.Outcome = "No eligible instances"
	}
	s.state.Schedules[id] = sch
	if err := s.save(); err != nil {
		s.state.Schedules[id] = before
		return err
	}
	if len(jobs) > 0 {
		s.running = true
		go s.mapLab(jobs, trigger, id)
	}
	return nil
}

// PocketBase calls tick on the minute. Next keeps interval schedules
// independent of wall-clock cron expressions, including after a restart.
func (s *Server) tick() {
	s.Lock()
	defer s.Unlock()
	if s.running || s.state.Stopped || !s.state.Enabled {
		return
	}
	at := types.NowDateTime()
	due, err := s.app.FindRecordsByFilter(schedules, "enabled = true && next != '' && next <= {:now}", "next", 0, 0, dbx.Params{"now": at.String()})
	if err != nil {
		s.app.Logger().Error("Could not read due Dartex schedules", "error", err)
		return
	}
	for _, record := range due {
		id := record.GetString("key")
		if _, exists := s.env(id); !exists {
			continue
		}
		if err := s.startSchedule(id, at.Time(), "Scheduled"); err != nil {
			s.app.Logger().Error("Could not start a Dartex schedule", "environment", id, "error", err)
		}
		if s.running {
			return
		}
	}
	s.analyzePending()
}

type action struct {
	Action, Environment, ID, Target, Method, RoleARN, Region, Probe string
	Minutes                                                         int
	Instances                                                       []string
	Endpoint                                                        Endpoint
	Report                                                          *Report
}

func (s *Server) collectionAction(w http.ResponseWriter, r *http.Request) {
	var in action
	if !decodeInput(w, r, &in, maxInventoryReport+2048) {
		return
	}
	s.Lock()
	defer s.Unlock()
	env, ok := s.env(in.Environment)
	if !ok || !s.canUse(r, env.ID) {
		http.Error(w, "Unknown environment", 404)
		return
	}
	u := s.actor(r)
	if u.Role != "admin" && !slices.Contains([]string{"pause", "resume", "run", "collect", "schedule", "remove", "upload", "retry"}, in.Action) {
		http.Error(w, "Administrator required.", 403)
		return
	}
	if len(s.state.Users) == 0 && slices.Contains([]string{"endpoint", "test", "register", "issue"}, in.Action) {
		http.Error(w, "Create the first administrator in Settings first.", 403)
		return
	}
	if in.Action == "test" {
		if err := in.Endpoint.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.Unlock()
		_, err := infer(r.Context(), in.Endpoint, []change{{ID: "example", Current: "The synthetic report check passed."}})
		s.Lock()
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		jsonReply(w, map[string]bool{"ok": true})
		return
	}
	if in.Action == "collect" {
		jobs := s.scheduledJobs(Schedule{Environment: env.ID})
		if s.running || len(jobs) == 0 {
			http.Error(w, "Collection is unavailable.", http.StatusConflict)
			return
		}
		s.running = true
		go s.mapLab(jobs, "Manual", "")
		jsonReply(w, true)
		return
	}
	if in.Action == "run" {
		if err := s.startSchedule(env.ID, time.Now().UTC(), "Run once"); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		jsonReply(w, true)
		return
	}
	if s.running && in.Action != "pause" {
		http.Error(w, "Collection is running. Retry when it finishes.", 409)
		return
	}
	before, _ := json.Marshal(s.state)
	var result any = true
	var err error
	id := env.ID
	switch in.Action {
	case "schedule":
		if in.Minutes < 1 || in.Minutes > 43200 {
			http.Error(w, "Choose an interval of 1 to 43200 minutes.", 400)
			return
		}
		for _, instance := range in.Instances {
			if !s.configured[instance] || s.state.Sources[instance].Environment != id || s.state.Registered[instance].uploadOnly() {
				http.Error(w, "Select eligible instances within this environment.", 400)
				return
			}
		}
		sch := Schedule{Environment: id, Instances: in.Instances, Minutes: in.Minutes, Enabled: true, Next: time.Now().UTC().Add(time.Duration(in.Minutes) * time.Minute)}
		s.state.Schedules[id] = sch
	case "pause", "resume", "remove":
		sch, exists := s.state.Schedules[id]
		if !exists {
			http.NotFound(w, r)
			return
		}
		sch.Enabled = in.Action == "resume"
		if sch.Enabled {
			sch.Next = time.Now().UTC().Add(time.Duration(sch.Minutes) * time.Minute)
		}
		s.state.Schedules[id] = sch
		if in.Action == "remove" {
			delete(s.state.Schedules, id)
		}
	case "endpoint":
		if err = in.Endpoint.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		previous := s.state.Endpoints[id]
		if s.analyzing == id && previous != in.Endpoint {
			s.cancelReview()
		}
		s.state.Endpoints[id] = in.Endpoint
		a := s.state.Analysis[id]
		a.RetryAt = time.Time{}
		a.Attempts = 0
		if !in.Endpoint.Alerting {
			a.AlertingPending, a.AlertingStatus = false, ""
		} else if previous != in.Endpoint && (s.state.Revisions[id] != "" || len(a.Pending) > 0) {
			a.AlertingPending, a.AlertingStatus = true, "Review queued"
		}
		s.state.Analysis[id] = a
	case "disconnect":
		if s.analyzing == id {
			s.cancelReview()
		}
		delete(s.state.Endpoints, id)
		a := s.state.Analysis[id]
		a.AlertingPending, a.AlertingStatus = false, ""
		if len(a.Pending) > 0 {
			a.Status = "Analysis pending"
		}
		s.state.Analysis[id] = a
	case "refresh-alerting":
		a := s.state.Analysis[id]
		if !s.state.Endpoints[id].Alerting || (s.state.Revisions[id] == "" && len(a.Pending) == 0) {
			http.Error(w, "Enable alerting recommendations and collect evidence first.", 409)
			return
		}
		if s.analyzing == id {
			http.Error(w, "This environment is already being reviewed.", 409)
			return
		}
		a.AlertingPending, a.AlertingStatus = true, "Review queued"
		a.RetryAt = time.Time{}
		s.state.Analysis[id] = a
	case "retry":
		a := s.state.Analysis[id]
		if len(a.Pending) == 0 || s.state.Endpoints[id].URL == "" {
			http.Error(w, "Configure an endpoint and collect a change first.", 409)
			return
		}
		a.RetryAt = time.Time{}
		a.Attempts = 0
		s.state.Analysis[id] = a
	case "register", "issue", "revoke", "upload":
		result, err = s.sourceAction(env, in)
	default:
		http.Error(w, "Unknown operation", 400)
		return
	}
	if err == nil {
		s.state.record(fmt.Sprintf("%s · %s · %s", s.actor(r).Name, env.Name, in.Action))
		err = s.save()
	}
	if err != nil {
		s.state = State{}
		json.Unmarshal(before, &s.state)
		s.syncRegistrations()
		http.Error(w, err.Error(), 400)
		return
	}
	s.analyzePending()
	jsonReply(w, result)
}

func (s *Server) buildTree(env lab.Environment, at string, sources []wiki.Source) wiki.Snapshot {
	tree := wiki.Build(env, at, sources)
	servicePages := map[string]string{}
	for _, source := range sources {
		reg, ok := s.state.Registered[source.ID]
		if !ok || reg.Method == "inventory" || reg.Method == "mariadb" {
			continue
		}
		tree.AddInventory(source, reg.isHost(), reg.Section)
		if reg.Method == "health" {
			servicePages[reg.Probe] = reg.Section + "/" + source.ID
		}
	}
	for _, source := range sources {
		reg := s.state.Registered[source.ID]
		if reg.Method != "mariadb" {
			continue
		}
		pageID := servicePages[reg.Probe]
		if !strings.HasPrefix(pageID, "datastores/") {
			pageID = ""
		}
		servicePages[reg.Probe] = tree.AddMariaDBInventory(source, pageID)
	}
	for _, source := range sources {
		if snapshot := s.state.Sources[source.ID].Result.Inventory; snapshot != nil {
			tree.AddAssetInventory(source, *snapshot, servicePages)
		}
	}
	return tree
}

func decodeInput(w http.ResponseWriter, r *http.Request, v any, size int64) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, size))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid request or unsupported fields.", 400)
		return false
	}
	return true
}
func jsonReply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) cancelReview() {
	if s.cancelAnalysis != nil {
		s.analysisSerial++
		s.cancelAnalysis()
	}
}
