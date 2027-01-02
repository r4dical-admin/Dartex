// Dartex beta serves a loopback-only workspace with synthetic lab fixtures.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"dartex/internal/lab"
	"dartex/internal/wiki"
	"dartex/web"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
	_ "github.com/pocketbase/pocketbase/migrations"
)

type Observation struct {
	ID, Name, Source              string
	PluginID, Environment, Target string
	Host                          bool
	Enabled                       bool
	NeedsRefresh                  bool
	Calls                         int
	Observed, Failure             string
	Result                        lab.Result
}
type Event struct{ At, Detail string }
type State struct {
	Collection
	Enabled, Stopped                    bool
	Plugins                             map[string]bool
	Sources                             map[string]Observation
	Revisions                           map[string]string
	Updated                             map[string]string
	Revision, LastRun, Access, Incident string
	Events                              []Event
}
type Server struct {
	wikiDrafts     []wikiDraft
	analyzing      string
	analysisSerial int
	cancelAnalysis context.CancelFunc
	sync.Mutex
	app             *core.BaseApp
	state           State
	running         bool
	active          map[string]context.CancelFunc
	generation      map[string]int
	environments    []lab.Environment
	catalog         map[string]environmentRecord
	healthTargets   map[string]healthTarget
	mariaDBTargets  map[string]mariaDBTarget
	instances       []lab.Instance
	configured      map[string]bool
	mcp             *mcpConfig
	sso             *ssoConfig
	pqcEvidenceFile string
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func (s *State) record(detail string) {
	s.Events = append([]Event{{now(), detail}}, s.Events...)
	if len(s.Events) > 200 {
		s.Events = s.Events[:200]
	}
}

func (s *Server) load() error {
	restored, err := s.restoreRecords()
	if err != nil {
		return err
	}
	if !restored {
		s.state = State{Enabled: true, Sources: map[string]Observation{}, Access: "Unknown", Incident: "Ready"}
		s.state.record("Created the isolated reporting lab")
		if err := s.readLegacyState(); err != nil {
			return err
		}
	}
	if s.state.Plugins == nil {
		// In the first beta a switch controlled the whole type. Preserve
		// those choices, including for newly registered sibling instances.
		s.state.Plugins = map[string]bool{}
		for id, o := range s.state.Sources {
			s.state.Plugins[id] = o.Enabled
			o.Enabled = true
			s.state.Sources[id] = o
		}
	}
	if s.state.Revisions == nil {
		s.state.Revisions = map[string]string{"lab": s.state.Revision}
	}
	if s.state.Updated == nil {
		s.state.Updated = map[string]string{"lab": s.state.LastRun}
	}
	for id := range lab.Plugins {
		if _, ok := s.state.Plugins[id]; !ok {
			s.state.Plugins[id] = true
		}
	}
	s.loadEnvironmentCatalog()
	_, s.instances = lab.Registry(os.Getenv("DARTEX_PREVIEW") == "1")
	s.configured = map[string]bool{}
	for _, p := range s.instances {
		if s.configured[p.ID] || lab.Plugins[p.PluginID] == "" {
			return fmt.Errorf("invalid instance %q", p.ID)
		}
		s.configured[p.ID] = true
		item, exists := s.state.Sources[p.ID]
		if !exists {
			item = Observation{ID: p.ID, Enabled: true}
		}
		if item.PluginID != "" && (item.PluginID != p.PluginID || item.Environment != p.Environment || item.Target != p.Target) {
			return fmt.Errorf("instance identity changed for %q", p.ID)
		}
		item.PluginID, item.Environment, item.Target, item.Host = p.PluginID, p.Environment, p.Target, p.Host
		item.Name, item.Source = lab.Plugins[p.PluginID], p.Source
		s.state.Sources[p.ID] = item
	}
	s.initCollection()
	for id, o := range s.state.Sources {
		if !s.configured[id] {
			o.NeedsRefresh = true
			s.state.Sources[id] = o
		}
	}
	if restored {
		return s.save()
	}
	if err := s.commit(s.importLegacy); err != nil {
		return err
	}
	for key, user := range s.state.Users {
		user.Hash = ""
		s.state.Users[key] = user
	}
	return nil
}
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	view := s.state
	view.Sources = map[string]Observation{}
	view.Revisions = map[string]string{}
	view.Updated = map[string]string{}
	for id := range s.configured {
		view.Sources[id] = s.state.Sources[id]
	}
	for _, e := range s.environments {
		view.Revisions[e.ID] = s.state.Revisions[e.ID]
		view.Updated[e.ID] = s.state.Updated[e.ID]
	}
	actor := s.filterSnapshot(r, &view)
	if actor.Role == "" {
		http.Error(w, "Sign in.", 401)
		return
	}
	analyzing := s.analyzing
	if !actor.allows(analyzing) {
		analyzing = ""
	}
	archived := []lab.Environment{}
	healthOptions := []healthTargetOption{}
	mariaDBOptions := []healthTargetOption{}
	ssoIssuer := ""
	if actor.Role == "admin" {
		if s.sso != nil {
			ssoIssuer = s.sso.issuer
		}
		archived = s.listEnvironments(true)
		for _, target := range s.healthTargets {
			healthOptions = append(healthOptions, healthTargetOption{ID: target.ID, Name: target.Name})
		}
		for _, target := range s.mariaDBTargets {
			mariaDBOptions = append(mariaDBOptions, healthTargetOption{ID: target.ID, Name: target.Name})
		}
		byID := func(a, b healthTargetOption) int { return strings.Compare(a.ID, b.ID) }
		slices.SortFunc(healthOptions, byID)
		slices.SortFunc(mariaDBOptions, byID)
	}
	json.NewEncoder(w).Encode(struct {
		State
		Actor                User
		Analyzing            string
		Running              bool
		Environments         []lab.Environment
		ArchivedEnvironments []lab.Environment
		HealthTargets        []healthTargetOption
		MariaDBTargets       []healthTargetOption
		SSOIssuer            string
	}{view, actor, analyzing, s.running, s.visibleEnvironments(actor), archived, healthOptions, mariaDBOptions, ssoIssuer})
}
func (s *Server) available(id string) bool {
	o := s.state.Sources[id]
	return s.configured[id] && s.state.Enabled && !s.state.Stopped && s.state.Plugins[o.PluginID] && o.Enabled
}
func (s *Server) jobs() map[string]int {
	jobs := map[string]int{}
	for id := range s.configured {
		if s.available(id) && !s.state.Registered[id].uploadOnly() {
			jobs[id] = s.generation[id]
		}
	}
	return jobs
}
func (s *Server) invalidate(id string) {
	s.generation[id]++
	s.cancelReview()
	item := s.state.Sources[id]
	if !s.available(id) {
		item.NeedsRefresh = true
		s.state.Sources[id] = item
		if id == "linux" || id == "postgresql" {
			s.state.Access = "Unknown"
		}
	}
	if cancel := s.active[id]; cancel != nil {
		cancel()
	}
}
func (s *Server) change(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Action, ID string
		Value      bool
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil {
		http.Error(w, "Invalid request", 400)
		return
	}
	s.Lock()
	defer s.Unlock()
	if s.actor(r).Role != "admin" {
		http.Error(w, "Administrator required.", 403)
		return
	}
	previous, _ := json.Marshal(s.state)
	switch input.Action {
	case "map":
		jobs := s.jobs()
		if len(jobs) == 0 || s.running {
			http.Error(w, "Mapping unavailable", 409)
			return
		}
		s.running = true
		go s.mapLab(jobs, "Manual", "")
		s.snapshot(w, r)
		return
	case "global", "stop", "all":
		if input.Action == "global" {
			s.state.Enabled = input.Value
		}
		if input.Action == "stop" {
			s.state.Stopped = input.Value
		}
		if input.Action == "all" {
			for id := range s.state.Plugins {
				s.state.Plugins[id] = input.Value
			}
		}
		for id := range s.configured {
			if input.Action == "all" {
				item := s.state.Sources[id]
				item.Enabled = input.Value
				s.state.Sources[id] = item
			}
			s.invalidate(id)
		}
		label := map[string]string{"global": "Plugin dispatch", "stop": "Emergency stop", "all": "All plugin selections"}[input.Action]
		s.state.record(label + onOff(input.Value))
	case "plugin":
		name, ok := lab.Plugins[input.ID]
		if _, found := s.state.Plugins[input.ID]; found {
			switch input.ID {
			case "capacity":
				name, ok = "Host capacity", true
			case serviceHealthPlugin:
				name, ok = "Service health", true
			case mariaDBPlugin:
				name, ok = "MariaDB", true
			case inventoryPlugin:
				name, ok = "Asset inventory", true
			}
		}
		if !ok {
			http.Error(w, "Unknown plugin", 404)
			return
		}
		s.state.Plugins[input.ID] = input.Value
		for id := range s.configured {
			if s.state.Sources[id].PluginID == input.ID {
				s.invalidate(id)
			}
		}
		s.state.record(name + onOff(input.Value))
	case "instance":
		if !s.configured[input.ID] {
			http.Error(w, "Unknown instance", 404)
			return
		}
		item := s.state.Sources[input.ID]
		item.Enabled = input.Value
		s.state.Sources[input.ID] = item
		s.invalidate(input.ID)
		s.state.record(item.Name + " · " + item.Environment + " / " + item.Target + onOff(input.Value))
	case "incident":
		allowed := map[string]string{"Ready": "Open", "Open": "Investigating", "Investigating": "Resolved", "Resolved": "Open"}
		if next := allowed[s.state.Incident]; next == "" || input.ID != next {
			http.Error(w, "Incident changed, reload it", 409)
			return
		}
		s.state.Incident = input.ID
		s.state.record("Synthetic INC-82 · " + input.ID)
	default:
		http.Error(w, "Unknown request", 400)
		return
	}
	if err := s.save(); err != nil {
		json.Unmarshal(previous, &s.state)
		s.state.Stopped = true
		http.Error(w, "Storage error. Dispatch suspended.", 500)
		return
	}
	s.snapshot(w, r)
}
func onOff(on bool) string {
	if on {
		return " enabled"
	}
	return " disabled"
}

func (s *Server) mapLab(jobs map[string]int, trigger, schedule string) {
	s.mapLabRun(jobs, trigger, schedule, nil)
}

func (s *Server) mapLabRun(jobs map[string]int, trigger, schedule string, run *mcpRun) {
	s.Lock()
	instances := append([]lab.Instance(nil), s.instances...)
	s.Unlock()
	pqcEvidence := s.pqcEvidence()
	readings := map[string]Observation{}
	for _, p := range instances {
		s.Lock()
		version, ok := jobs[p.ID]
		if !ok || !s.available(p.ID) || s.generation[p.ID] != version {
			s.Unlock()
			continue
		}
		if run != nil {
			actor, err := s.mcpActor(run.token, scopeRun)
			if err != nil || !actor.allows(run.Environment) {
				s.Unlock()
				continue
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		s.active[p.ID] = cancel
		item := s.state.Sources[p.ID]
		item.Calls++
		s.state.Sources[p.ID] = item
		s.Unlock()
		result, err := p.Read(ctx)
		cancel()
		if err == nil {
			pqcEvidence.apply(p.Environment, p.ID, &result)
		}
		s.Lock()
		delete(s.active, p.ID)
		if err == nil {
			item.Observed = now()
			item.NeedsRefresh = false
			item.Result = result
			item.Failure = ""
		} else {
			log.Printf("collector %s failed (%T)", p.ID, err)
			item.Failure = "Check failed. Last successful evidence retained."
		}
		readings[p.ID] = item
		s.Unlock()
	}
	s.Lock()
	defer s.Unlock()
	defer func() { s.running = false; s.analyzePending() }()
	before, _ := json.Marshal(s.state)
	count, failed := 0, 0
	checked := map[string]bool{}
	accepted := map[string]Observation{}
	for id, item := range readings {
		if !s.available(id) || s.generation[id] != jobs[id] {
			continue
		}
		s.state.Sources[id] = item
		accepted[id] = item
		checked[item.Environment] = true
		count++
		if item.Failure != "" {
			failed++
		}
	}
	if count == 0 {
		if sch, ok := s.state.Schedules[schedule]; ok {
			sch.Outcome = "Canceled"
			s.state.Schedules[schedule] = sch
		}
		if run != nil {
			s.finishMCPRun(run, accepted, "Canceled")
		}
		if schedule != "" || run != nil {
			if err := s.commit(run.save); err != nil {
				log.Printf("could not persist canceled collection (%T)", err)
			}
		}
		return
	}
	if checked["lab"] {
		a, b := s.state.Sources["linux"], s.state.Sources["postgresql"]
		old := s.state.Access
		s.state.Access = "Unknown"
		valid := func(id string) bool {
			v := s.state.Sources[id]
			return v.Observed != "" && !v.NeedsRefresh && v.Failure == "" && s.available(id)
		}
		if valid("linux") && valid("postgresql") && a.Result.Proof && !b.Result.Proof {
			s.state.Access = "Denied"
		} else if valid("linux") && valid("postgresql") && a.Result.Proof && b.Result.Proof {
			s.state.Access = "Verified"
		}
		if old != s.state.Access {
			s.state.record("report-reader · " + old + " to " + s.state.Access)
		}
	}
	s.state.LastRun = now()
	s.state.record(fmt.Sprintf("Mapping finished · %d instances checked · %d failed", count, failed))
	var err error
	for _, env := range s.environments {
		if !checked[env.ID] {
			continue
		}
		var failures []string
		for id, o := range accepted {
			if o.Environment == env.ID && o.Failure != "" {
				failures = append(failures, id)
			}
		}
		if err = s.complete(env, trigger, failures); err != nil {
			break
		}
		if sch, ok := s.state.Schedules[schedule]; ok {
			sch.Outcome = s.state.Runs[0].Outcome
			s.state.Schedules[schedule] = sch
		}
	}
	if err == nil {
		s.state.Revision = s.state.Revisions["lab"]
		if run != nil {
			s.finishMCPRun(run, accepted, "Completed")
		}
		err = s.commit(run.save)
	}
	if err != nil {
		s.wikiDrafts = nil
		log.Printf("could not publish snapshot (%T)", err)
		json.Unmarshal(before, &s.state)
		s.state.Stopped = true
		s.state.record("Publication failed. Dispatch suspended.")
		if run != nil {
			s.finishMCPRun(run, accepted, "Failed")
		}
		if s.commit(run.save) != nil {
			log.Print("persistence unavailable")
		}
	}
}

func (s *Server) wikiSources(env lab.Environment) []wiki.Source {
	var sources []wiki.Source
	for _, p := range s.instances {
		if p.Environment != env.ID || (s.state.Registered[p.ID].uploadOnly() && s.state.Sources[p.ID].Observed == "") {
			continue
		}
		o := s.state.Sources[p.ID]
		status := "Collected"
		switch {
		case !s.available(o.ID) || o.NeedsRefresh:
			status = "Paused or awaiting refresh"
		case o.Failure != "":
			status = "Check failed · Retained evidence"
		case o.Observed == "":
			status = "Awaiting first observation"
		}
		sources = append(sources, wiki.Source{
			ID: o.ID, Plugin: o.Name, Target: o.Target, Status: status,
			Observed: o.Observed, Summary: strings.TrimSpace(o.Result.Summary + " " + o.Failure), Facts: o.Result.Facts,
			PQC: o.Result.PQC,
		})
	}
	return sources
}

func (s *Server) publish(env lab.Environment, summary string, alerts map[string]wiki.AlertingReview) (string, error) {
	state := s.state
	sources := s.wikiSources(env)
	var body strings.Builder
	if env.ID == "lab" {
		fmt.Fprintf(&body, "\n## Account access\n\napp-01 / report-reader → db-01 / orders-pg · SELECT daily_totals · %s\n", state.Access)
	}
	// Observation times do not create a new revision when configuration and
	// evidence outcomes are unchanged.
	canonicalSources := append([]wiki.Source(nil), sources...)
	for i := range canonicalSources {
		canonicalSources[i].Observed = ""
	}
	canonical := s.buildTree(env, "", canonicalSources)
	canonical.Analysis = summary
	canonical.SetAlerting(alerts)
	facts, err := json.Marshal(canonical)
	if err != nil {
		return "", err
	}
	semantic := fmt.Sprintf("%x", sha256.Sum256(append(facts, body.String()...)))
	if rev := state.Revisions[env.ID]; rev != "" {
		version, err := readWikiVersion(s.app, env.ID, rev)
		if err != nil {
			return "", err
		}
		previous, err := s.readWikiFile(version, "index.md")
		if err != nil {
			return "", err
		}
		if bytes.Contains(previous, []byte("facts: "+semantic+"\n")) {
			return rev, nil
		}
	}
	var meta strings.Builder
	fmt.Fprintf(&meta, "---\nenvironment: %s\nfacts: %s\npublished: %s\nevidence:\n", env.ID, semantic, state.LastRun)
	for _, p := range s.instances {
		if p.Environment != env.ID || (s.state.Registered[p.ID].uploadOnly() && state.Sources[p.ID].Observed == "") {
			continue
		}
		fmt.Fprintf(&meta, "  %s: %s\n", p.ID, state.Sources[p.ID].Observed)
	}
	snapshot := s.buildTree(env, state.LastRun, sources)
	snapshot.Analysis = summary
	snapshot.SetAlerting(alerts)
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", err
	}
	message := "Mapping " + state.LastRun
	if review := state.Analysis[env.ID]; review.AlertingPending && len(review.Pending) == 0 {
		message = "Alerting review " + now()
	}
	draft, err := s.draftWiki(env.ID, message)
	if err != nil {
		return "", err
	}
	for name := range draft.Files {
		if !strings.HasPrefix(name, "edits/") {
			delete(draft.Files, name)
		}
	}
	draft.addFile("wiki.json", data)
	draft.addFile("index.md", []byte(meta.String()+"---\n"+snapshot.Markdown("overview")+body.String()))
	for _, id := range snapshot.PageIDs() {
		if id != "overview" {
			draft.addFile(wikiPageFile(id), []byte(snapshot.Markdown(id)))
		}
	}
	s.wikiDrafts = append(s.wikiDrafts, draft)
	return draft.ID, nil
}
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	id := r.URL.Query().Get("environment")
	if id == "" {
		id = "lab"
	}
	if _, exists := s.env(id); !exists || !s.canUse(r, id) {
		http.NotFound(w, r)
		return
	}
	rev := s.state.Revisions[id]
	if rev == "" {
		http.Error(w, "Run mapping to publish the first wiki.", 404)
		return
	}
	versions, err := s.wikiHistory(id, rev)
	if err != nil {
		http.Error(w, "History unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.URL.Path == "/api/history" {
		io.WriteString(w, wikiRevisionText(versions))
		return
	}
	version := versions[0]
	if selected := r.URL.Query().Get("rev"); selected != "" {
		found := false
		for _, candidate := range versions {
			if candidate.ID == selected {
				version = candidate
				found = true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
	}
	if r.URL.Path == "/api/wiki-tree" {
		data, err := s.readWikiFile(version, "wiki.json")
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Wiki unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(data)
		return
	}
	page := r.URL.Query().Get("page")
	if page == "" {
		page = "overview"
	}
	tree, err := s.wikiTree(version)
	if page != "overview" && (err != nil || tree.Pages[page].ID != page) {
		http.NotFound(w, r)
		return
	}
	file := wikiPageFile(page)
	edit, editErr := s.readWikiFile(version, editFile(page))
	if editErr != nil && !errors.Is(editErr, fs.ErrNotExist) {
		http.Error(w, "Wiki unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.URL.Query().Get("view") == "rendered-edit" {
		if editErr != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var rendered bytes.Buffer
		var pinned string
		if version.ID != rev {
			pinned = version.ID
		}
		if err != nil || tree.RenderMarkdown(&rendered, edit, file, pinned) != nil {
			http.Error(w, "Could not render the edited page.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct{ HTML string }{rendered.String()})
		return
	}
	data := edit
	if editErr != nil || r.URL.Query().Get("view") == "collected" {
		data, err = s.readWikiFile(version, file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Write(data)
}
func main() {
	if os.Getenv("DARTEX_MODE") != "lab" {
		log.Fatal("Set DARTEX_MODE=lab to start the isolated beta")
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: "/data/pb_data"})
	if err := app.Bootstrap(); err != nil {
		log.Fatal(err)
	}
	defer app.ResetBootstrapState()
	if app.Settings().S3.Enabled || app.Settings().Backups.S3.Enabled {
		log.Fatal("Dartex requires local PocketBase file and backup storage")
	}
	if err := app.RunAppMigrations(); err != nil {
		log.Fatal(err)
	}
	targets, err := loadHealthTargets(os.Getenv("DARTEX_HEALTH_TARGETS"))
	if err != nil {
		log.Fatal(err)
	}
	databases, err := loadMariaDBTargets(os.Getenv("DARTEX_MARIADB_TARGETS"))
	if err != nil {
		log.Fatal(err)
	}
	mcp, err := loadMCPConfig()
	if err != nil {
		log.Fatal(err)
	}
	sso, err := loadSSOConfig()
	if err != nil {
		log.Fatal(err)
	}
	s := &Server{app: app, active: map[string]context.CancelFunc{}, generation: map[string]int{}, healthTargets: targets, mariaDBTargets: databases, mcp: mcp, sso: sso}
	s.pqcEvidenceFile = os.Getenv("DARTEX_PQC_EVIDENCE_FILE")
	if err := s.load(); err != nil {
		log.Fatal(err)
	}
	if err := s.interruptMCPRuns(); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { s.Lock(); defer s.Unlock(); s.snapshot(w, r) })
	mux.HandleFunc("POST /api/control", s.change)
	mux.HandleFunc("POST /api/collection", s.collectionAction)
	mux.HandleFunc("POST /api/environments", s.manageEnvironment)
	mux.HandleFunc("POST /api/users", s.users)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/auth", func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, map[string]bool{"SSO": s.sso.matches(r)})
	})
	mux.HandleFunc("GET "+ssoStartPath, s.startSSO)
	mux.HandleFunc("GET "+ssoCallbackPath, s.finishSSO)
	mux.HandleFunc("POST /api/report", s.report)
	mux.HandleFunc("GET /api/script", s.script)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		jsonReply(w, map[string]bool{"Running": s.running})
	})
	mux.HandleFunc("GET /api/history", s.history)
	mux.HandleFunc("GET /api/wiki", s.history)
	mux.HandleFunc("POST /api/wiki", s.editWiki)
	mux.HandleFunc("GET /api/wiki-tree", s.history)
	mux.HandleFunc("GET /api/wiki-search", s.searchWiki)
	mux.HandleFunc("GET /license", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFile(w, r, "/LICENSE")
	})
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	mcpHandler := s.mcpHandler()
	port := os.Getenv("DARTEX_LOCAL_PORT")
	if port == "" {
		port = "8740"
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == mcpPath || r.URL.Path == mcpMetadataPath {
			if mcpHandler == nil {
				http.NotFound(w, r)
			} else {
				mcpHandler.ServeHTTP(w, r)
			}
			return
		}
		local := r.Host == "127.0.0.1:"+port || r.Host == "localhost:"+port
		ssoOrigin := s.sso.matches(r)
		if !local && !ssoOrigin {
			http.Error(w, "Local lab only", 403)
			return
		}
		if !local {
			s.Lock()
			initialized := len(s.state.Users) > 0
			s.Unlock()
			if !initialized {
				http.Error(w, "Create the first Dartex administrator locally.", 403)
				return
			}
		}
		origin := "http://" + r.Host
		if ssoOrigin {
			origin = s.sso.console.String()
		}
		if r.Method == "POST" && r.URL.Path != "/api/report" && (r.Header.Get("X-Dartex") != "lab" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin)) {
			http.Error(w, "Rejected origin", 403)
			return
		}
		if s.authorize(w, r) {
			mux.ServeHTTP(w, r)
		}
	})
	if jobs := s.jobs(); s.state.LastRun == "" && len(jobs) > 0 {
		s.running = true
		go s.mapLab(jobs, "Manual", "")
	}
	if err := app.Cron().Add("dartex-collection", "* * * * *", s.tick); err != nil {
		log.Fatal(err)
	}
	app.Cron().Start()
	s.tick()
	log.Print("Dartex beta · local workspace · use at your own risk · see /license")
	server := http.Server{Addr: ":8740", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 130 * time.Second}
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
