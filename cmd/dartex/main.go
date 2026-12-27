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
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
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
	sessions       map[string]session
	analyzing      string
	analysisSerial int
	cancelAnalysis context.CancelFunc
	sync.Mutex
	app          *core.BaseApp
	state        State
	running      bool
	active       map[string]context.CancelFunc
	generation   map[string]int
	environments []lab.Environment
	instances    []lab.Instance
	configured   map[string]bool
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func (s *State) record(detail string) {
	s.Events = append([]Event{{now(), detail}}, s.Events...)
	if len(s.Events) > 200 {
		s.Events = s.Events[:200]
	}
}

func (s *Server) load() error {
	if _, err := s.app.DB().NewQuery("CREATE TABLE IF NOT EXISTS dartex_state (id INTEGER PRIMARY KEY, body TEXT NOT NULL)").Execute(); err != nil {
		return err
	}
	var row struct{ Body string }
	err := s.app.DB().NewQuery("SELECT coalesce((SELECT body FROM dartex_state WHERE id=1),'') AS body").One(&row)
	if err != nil {
		return err
	}
	if row.Body == "" {
		s.state = State{Enabled: true, Sources: map[string]Observation{}, Access: "Unknown", Incident: "Ready"}
		s.state.record("Created the isolated reporting lab")
	} else if err := json.Unmarshal([]byte(row.Body), &s.state); err != nil {
		return err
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
	s.environments, s.instances = lab.Registry(os.Getenv("DARTEX_PREVIEW") == "1")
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
	return s.save()
}
func (s *Server) save() error {
	raw, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	_, err = s.app.DB().NewQuery("INSERT OR REPLACE INTO dartex_state(id,body) VALUES (1,{:body})").Bind(dbx.Params{"body": string(raw)}).Execute()
	return err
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
	json.NewEncoder(w).Encode(struct {
		State
		Actor        User
		Analyzing    string
		Running      bool
		Environments []lab.Environment
	}{view, actor, analyzing, s.running, s.visibleEnvironments(actor)})
}
func (s *Server) available(id string) bool {
	o := s.state.Sources[id]
	return s.configured[id] && s.state.Enabled && !s.state.Stopped && s.state.Plugins[o.PluginID] && o.Enabled
}
func (s *Server) jobs() map[string]int {
	jobs := map[string]int{}
	for id := range s.configured {
		if s.available(id) && !s.state.Registered[id].isHost() {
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
		if _, found := s.state.Plugins["capacity"]; found && input.ID == "capacity" {
			name, ok = "Host capacity", true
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
	s.Lock()
	instances := append([]lab.Instance(nil), s.instances...)
	s.Unlock()
	readings := map[string]Observation{}
	for _, p := range instances {
		s.Lock()
		version, ok := jobs[p.ID]
		if !ok || !s.available(p.ID) || s.generation[p.ID] != version {
			s.Unlock()
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		s.active[p.ID] = cancel
		item := s.state.Sources[p.ID]
		item.Calls++
		s.state.Sources[p.ID] = item
		s.Unlock()
		result, err := p.Read(ctx)
		cancel()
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
	for id, item := range readings {
		if !s.available(id) || s.generation[id] != jobs[id] {
			continue
		}
		s.state.Sources[id] = item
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
			s.save()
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
		for id, o := range readings {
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
		err = s.save()
	}
	if err != nil {
		log.Printf("could not publish snapshot (%T)", err)
		json.Unmarshal(before, &s.state)
		s.state.Stopped = true
		s.state.record("Publication failed. Dispatch suspended.")
		if s.save() != nil {
			log.Print("persistence unavailable")
		}
	}
}

// Preserve the original reporting repository and its revision IDs. The
// environment comes from the closed registry, never from a request path.
type wikiDir string

func wikiFor(env lab.Environment) wikiDir {
	if env.ID == "lab" {
		return "/data/wiki"
	}
	return wikiDir("/data/wiki-" + env.ID)
}
func (wiki wikiDir) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = string(wiki)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
func (s *Server) publish(env lab.Environment, summary string) (string, error) {
	state := s.state
	repository := wikiFor(env)
	git := repository.git
	if err := os.MkdirAll(string(repository), 0700); err != nil {
		return "", err
	}
	if _, err := git("init", "-q"); err != nil {
		return "", err
	}
	var sources []wiki.Source
	var body strings.Builder
	if env.ID == "lab" {
		fmt.Fprintf(&body, "\n## Account access\n\napp-01 / report-reader → db-01 / orders-pg · SELECT daily_totals · %s\n", state.Access)
	}
	for _, p := range s.instances {
		if p.Environment != env.ID || (s.state.Registered[p.ID].isHost() && state.Sources[p.ID].Observed == "") {
			continue
		}
		o := state.Sources[p.ID]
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
		})
	}
	// Observation times do not create a new revision when configuration and
	// evidence outcomes are unchanged.
	canonicalSources := append([]wiki.Source(nil), sources...)
	for i := range canonicalSources {
		canonicalSources[i].Observed = ""
	}
	canonical := s.buildTree(env, "", canonicalSources)
	canonical.Analysis = summary
	facts, err := json.Marshal(canonical)
	if err != nil {
		return "", err
	}
	semantic := fmt.Sprintf("%x", sha256.Sum256(append(facts, body.String()...)))
	if rev := state.Revisions[env.ID]; rev != "" {
		previous, err := git("show", rev+":index.md")
		if err != nil {
			return "", err
		}
		if strings.Contains(previous, "facts: "+semantic+"\n") {
			return rev, nil
		}
	}
	var meta strings.Builder
	fmt.Fprintf(&meta, "---\nenvironment: %s\nfacts: %s\npublished: %s\nevidence:\n", env.ID, semantic, state.LastRun)
	for _, p := range s.instances {
		if p.Environment != env.ID || (s.state.Registered[p.ID].isHost() && state.Sources[p.ID].Observed == "") {
			continue
		}
		fmt.Fprintf(&meta, "  %s: %s\n", p.ID, state.Sources[p.ID].Observed)
	}
	snapshot := s.buildTree(env, state.LastRun, sources)
	snapshot.Analysis = summary
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", err
	}
	dir := string(repository)
	if err := os.WriteFile(filepath.Join(dir, "wiki.json"), data, 0600); err != nil {
		return "", err
	}
	paths := []string{"wiki.json", "index.md"}
	index := meta.String() + "---\n" + snapshot.Markdown("overview") + body.String()
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index), 0600); err != nil {
		return "", err
	}
	for _, id := range snapshot.PageIDs() {
		if id == "overview" {
			continue
		}
		path := id + ".md"
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			return "", err
		}
		if err := os.WriteFile(full, []byte(snapshot.Markdown(id)), 0600); err != nil {
			return "", err
		}
		paths = append(paths, path)
	}
	if _, err := git(append([]string{"add", "--"}, paths...)...); err != nil {
		return "", err
	}
	if _, err := git("-c", "user.name=Dartex", "-c", "user.email=beta@dartex.invalid", "commit", "-q", "--allow-empty", "-m", "Mapping "+state.LastRun); err != nil {
		return "", err
	}
	return git("rev-parse", "HEAD")
}
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	id := r.URL.Query().Get("environment")
	if id == "" {
		id = "lab"
	}
	var repository wikiDir
	for _, env := range s.environments {
		if env.ID == id {
			repository = wikiFor(env)
			break
		}
	}
	if repository == "" || !s.canUse(r, id) {
		http.NotFound(w, r)
		return
	}
	git := repository.git
	rev := s.state.Revisions[id]
	if rev == "" {
		http.Error(w, "Run mapping to publish the first wiki.", 404)
		return
	}
	versions, err := git("log", "--format=%H %s", "-60", rev)
	if err != nil {
		http.Error(w, "History unavailable", 503)
		return
	}
	if r.URL.Path == "/api/history" {
		io.WriteString(w, versions)
		return
	}
	if selected := r.URL.Query().Get("rev"); selected != "" {
		allowed := false
		for _, line := range strings.Split(versions, "\n") {
			id, _, _ := strings.Cut(line, " ")
			if id == selected {
				allowed = true
			}
		}
		if !allowed {
			http.NotFound(w, r)
			return
		}
		rev = selected
	}
	if r.URL.Path == "/api/wiki-tree" {
		data, err := repository.read(rev, "wiki.json")
		if err != nil {
			http.NotFound(w, r)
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
	tree, err := repository.tree(rev)
	if page != "overview" && (err != nil || tree.Pages[page].ID != page) {
		http.NotFound(w, r)
		return
	}
	file := wikiPageFile(page)
	edit, editErr := repository.read(rev, editFile(page))
	if r.URL.Query().Get("view") == "rendered-edit" {
		if editErr != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var rendered bytes.Buffer
		var pinned string
		if rev != s.state.Revisions[id] {
			pinned = rev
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
		data, err = repository.read(rev, file)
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
	s := &Server{app: app, active: map[string]context.CancelFunc{}, generation: map[string]int{}}
	if err := s.load(); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { s.Lock(); defer s.Unlock(); s.snapshot(w, r) })
	mux.HandleFunc("POST /api/control", s.change)
	mux.HandleFunc("POST /api/collection", s.collectionAction)
	mux.HandleFunc("POST /api/users", s.users)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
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
	mux.HandleFunc("GET /license", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFile(w, r, "/LICENSE")
	})
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		port := os.Getenv("DARTEX_LOCAL_PORT")
		if port == "" {
			port = "8740"
		}
		if r.Host != "127.0.0.1:"+port && r.Host != "localhost:"+port {
			http.Error(w, "Local lab only", 403)
			return
		}
		if r.Method == "POST" && r.URL.Path != "/api/report" && (r.Header.Get("X-Dartex") != "lab" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host)) {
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
	go s.scheduler(context.Background())
	log.Print("Dartex beta · local workspace · use at your own risk · see /license")
	server := http.Server{Addr: ":8740", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 130 * time.Second}
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
