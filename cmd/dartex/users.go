package main

import (
	"crypto/rand"
	"dartex/internal/lab"
	"encoding/hex"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type User struct{ Name, Role, Environment, Hash string }
type session struct {
	Name  string
	Until time.Time
}

func randomKey() string { var key [32]byte; rand.Read(key[:]); return hex.EncodeToString(key[:]) }

func (s *Server) actor(r *http.Request) User {
	if len(s.state.Users) == 0 {
		return User{Name: "Local lab", Role: "admin"}
	}
	cookie, err := r.Cookie("dartex_session")
	if err != nil {
		return User{}
	}
	v := s.sessions[cookie.Value]
	if time.Now().After(v.Until) {
		delete(s.sessions, cookie.Value)
		return User{}
	}
	u := s.state.Users[v.Name]
	u.Hash = ""
	return u
}
func (u User) allows(id string) bool {
	return u.Role != "" && (u.Environment == "" || u.Environment == id)
}
func (s *Server) canUse(r *http.Request, id string) bool { return s.actor(r).allows(id) }
func (s *Server) visibleEnvironments(u User) []lab.Environment {
	out := []lab.Environment{}
	for _, env := range s.environments {
		if u.allows(env.ID) {
			out = append(out, env)
		}
	}
	return out
}
func (s *Server) filterSnapshot(r *http.Request, v *State) User {
	u := s.actor(r)
	v.Users = map[string]User{}
	v.Registered = map[string]Registration{}
	v.Endpoints = map[string]Endpoint{}
	v.Analysis = map[string]Analysis{}
	v.Schedules = map[string]Schedule{}
	v.Runs = []Run{}
	if u.Role == "admin" {
		for k, user := range s.state.Users {
			user.Hash = ""
			v.Users[k] = user
		}
	}
	for id, o := range v.Sources {
		if !u.allows(o.Environment) {
			delete(v.Sources, id)
			continue
		}
		if item, ok := s.state.Registered[id]; ok {
			item.Issued = item.TokenHash != ""
			item.TokenHash = ""
			if u.Role != "admin" {
				item.RoleARN = ""
			}
			v.Registered[id] = item
		}
	}
	for id := range v.Revisions {
		if !u.allows(id) {
			delete(v.Revisions, id)
			delete(v.Updated, id)
			continue
		}
		if u.Role == "admin" {
			if ep, ok := s.state.Endpoints[id]; ok {
				v.Endpoints[id] = ep
			}
		}
		if a, ok := s.state.Analysis[id]; ok {
			a.Last = nil
			a.Published = nil
			a.PublishedText = nil
			v.Analysis[id] = a
		}
		if sch, ok := s.state.Schedules[id]; ok {
			v.Schedules[id] = sch
		}
	}
	for _, run := range s.state.Runs {
		if u.allows(run.Environment) {
			v.Runs = append(v.Runs, run)
		}
	}
	if u.Environment != "" {
		v.LastRun = v.Updated[u.Environment]
		v.Events = []Event{}
		v.Plugins = map[string]bool{}
		for _, o := range v.Sources {
			v.Plugins[o.PluginID] = s.state.Plugins[o.PluginID]
		}
		if !u.allows("lab") {
			v.Revision = ""
			v.Access = ""
			v.Incident = ""
		}
	}
	return u
}
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/health" || r.URL.Path == "/api/login" || r.URL.Path == "/api/report" {
		return true
	}
	s.Lock()
	defer s.Unlock()
	u := s.actor(r)
	if u.Role == "" {
		http.Error(w, "Sign in to Dartex.", 401)
		return false
	}
	if r.Method == "POST" && u.Role != "admin" && r.URL.Path != "/api/logout" &&
		!(r.URL.Path == "/api/collection" && u.Role == "operator") &&
		!(r.URL.Path == "/api/wiki" && (u.Role == "operator" || u.Role == "editor")) {
		http.Error(w, "Permission denied.", 403)
		return false
	}
	return true
}

func (s *Server) startSession(w http.ResponseWriter, name string) {
	key := randomKey()
	for id, v := range s.sessions {
		if time.Now().After(v.Until) {
			delete(s.sessions, id)
		}
	}
	s.sessions[key] = session{name, time.Now().Add(8 * time.Hour)}
	http.SetCookie(w, &http.Cookie{Name: "dartex_session", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 28800})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password string }
	if !decodeInput(w, r, &in, 1024) {
		return
	}
	s.Lock()
	u := s.state.Users[in.Name]
	s.Unlock()
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(in.Password)) != nil {
		http.Error(w, "Invalid username or password.", 401)
		return
	}
	s.Lock()
	defer s.Unlock()
	if s.state.Users[in.Name] != u {
		http.Error(w, "Account changed.", 401)
		return
	}
	s.startSession(w, u.Name)
	jsonReply(w, true)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	if c, err := r.Cookie("dartex_session"); err == nil {
		delete(s.sessions, c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "dartex_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	jsonReply(w, true)
}

var accountName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._@-]{1,63}$")

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	var in struct{ Action, Name, Password, Role, Environment string }
	if !decodeInput(w, r, &in, 2048) {
		return
	}
	s.Lock()
	defer s.Unlock()
	actor := s.actor(r)
	if actor.Role != "admin" {
		http.Error(w, "Admin required.", 403)
		return
	}
	old, exists := s.state.Users[in.Name]
	first := len(s.state.Users) == 0
	if in.Action == "remove" && exists && actor.Name != in.Name {
		delete(s.state.Users, in.Name)
		for key, v := range s.sessions {
			if v.Name == in.Name {
				delete(s.sessions, key)
			}
		}
	} else if in.Action == "add" && !exists && accountName.MatchString(in.Name) && len(in.Password) >= 12 && len(in.Password) <= 72 {
		if first && in.Role != "admin" {
			http.Error(w, "Create an administrator first.", 400)
			return
		}
		switch in.Role {
		case "admin":
			in.Environment = ""
		case "operator", "editor", "viewer":
			if _, valid := s.env(in.Environment); in.Environment != "" && !valid {
				http.Error(w, "Unknown environment.", 400)
				return
			}
		default:
			http.Error(w, "Invalid role.", 400)
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			http.Error(w, "Invalid password.", 400)
			return
		}
		s.state.Users[in.Name] = User{in.Name, in.Role, in.Environment, string(hash)}
	} else {
		http.Error(w, "Check the username, password length and account selection. You cannot remove your own account.", 400)
		return
	}
	s.state.record(actor.Name + " · " + in.Action + " account · " + in.Name)
	if s.save() != nil {
		if exists {
			s.state.Users[in.Name] = old
		} else {
			delete(s.state.Users, in.Name)
		}
		http.Error(w, "Storage unavailable.", 500)
		return
	}
	if first {
		s.startSession(w, in.Name)
	}
	jsonReply(w, true)
}
