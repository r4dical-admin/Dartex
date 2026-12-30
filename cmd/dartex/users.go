package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"dartex/internal/lab"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

type User struct {
	Name, Role, Environment, Hash string
	SSOIssuer, SSOSubject         string `json:",omitempty"`
	SSOOnly                       bool   `json:",omitempty"`
}

// Hash is populated only while importing the legacy state.
const sessionCookie = "dartex_session"
const sessionMaxAge = 8 * 60 * 60

func randomKey() string {
	var key [32]byte
	rand.Read(key[:])
	return hex.EncodeToString(key[:])
}

func accountByName(app core.App, name string) (*core.Record, error) {
	return app.FindFirstRecordByFilter(accounts, "username = {:name}", dbx.Params{"name": name})
}

func accountView(record *core.Record) User {
	return User{Name: record.GetString("username"), Role: record.GetString("role"), Environment: record.GetString("environment"),
		SSOIssuer: record.GetString("ssoissuer"), SSOSubject: record.GetString("ssosubject"), SSOOnly: record.GetBool("ssoonly")}
}

func loadUsers(app core.App) (map[string]User, error) {
	records, err := app.FindAllRecords(accounts)
	if err != nil {
		return nil, err
	}
	users := make(map[string]User, len(records))
	for _, record := range records {
		user := accountView(record)
		users[user.Name] = user
	}
	return users, nil
}

func (s *Server) sessionAccount(r *http.Request) *core.Record {
	name, _ := s.sessionCookieMode(r)
	cookie, err := r.Cookie(name)
	if err != nil {
		return nil
	}
	record, err := s.app.FindAuthRecordByToken(cookie.Value, core.TokenTypeAuth)
	if err != nil || record.Collection().Name != accounts {
		return nil
	}
	return record
}

func (s *Server) actor(r *http.Request) User {
	if len(s.state.Users) == 0 {
		return User{Name: "Local lab", Role: "admin"}
	}
	if record := s.sessionAccount(r); record != nil {
		return accountView(record)
	}
	return User{}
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
		if _, active := s.env(run.Environment); active && u.allows(run.Environment) {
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
	u.SSOIssuer, u.SSOSubject = "", ""
	return u
}
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/health" || r.URL.Path == "/api/auth" || r.URL.Path == "/api/login" || r.URL.Path == "/api/report" {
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

func (s *Server) sessionCookieMode(r *http.Request) (name string, secure bool) {
	if s.sso.matches(r) && s.sso.console.Scheme == "https" {
		return "__Host-" + sessionCookie, true
	}
	return sessionCookie, false
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	name, secure := s.sessionCookieMode(r)
	http.SetCookie(w, &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password string }
	if !decodeInput(w, r, &in, 1024) {
		return
	}
	record, err := accountByName(s.app, in.Name)
	if err != nil || record.GetBool("ssoonly") || !record.ValidatePassword(in.Password) {
		http.Error(w, "Invalid username or password.", http.StatusUnauthorized)
		return
	}
	token, err := record.NewAuthToken()
	if err != nil {
		http.Error(w, "Could not start session.", http.StatusInternalServerError)
		return
	}
	s.setSessionCookie(w, r, token, sessionMaxAge)
	jsonReply(w, true)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	if record := s.sessionAccount(r); record != nil {
		record.RefreshTokenKey()
		if err := s.app.Save(record); err != nil {
			http.Error(w, "Could not end session.", http.StatusInternalServerError)
			return
		}
	}
	s.setSessionCookie(w, r, "", -1)
	jsonReply(w, true)
}

var accountName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._@-]{1,63}$")

func setAccountFields(rec *core.Record, user User) {
	rec.Set("username", user.Name)
	rec.Set("role", user.Role)
	rec.Set("environment", user.Environment)
	rec.Set("ssoissuer", user.SSOIssuer)
	rec.Set("ssosubject", user.SSOSubject)
	rec.Set("ssoonly", user.SSOOnly)
}

func importAccounts(app core.App, legacy map[string]User) error {
	collection, err := app.FindCollectionByNameOrId(accounts)
	if err != nil {
		return err
	}
	for _, user := range legacy {
		rec := core.NewRecord(collection)
		setAccountFields(rec, user)
		rec.SetRaw(core.FieldNamePassword, &core.PasswordFieldValue{Hash: user.Hash})
		if err := app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action, Name, Password, Role, Environment, Subject string
		SSOOnly                                            bool
	}
	if !decodeInput(w, r, &in, 2048) {
		return
	}
	s.Lock()
	defer s.Unlock()
	actor := s.actor(r)
	if actor.Role != "admin" {
		http.Error(w, "Admin required.", http.StatusForbidden)
		return
	}
	_, exists := s.state.Users[in.Name]
	if in.Action == "bind-sso" {
		if s.sso == nil || !exists || in.Subject != "" && !validSSOSubject(in.Subject) {
			http.Error(w, "SSO is disabled, the account is unavailable, or the subject is invalid.", 400)
			return
		}
		if err := s.bindSSOIdentity(in.Name, in.Subject, actor.Name); err != nil {
			http.Error(w, "Could not save the SSO identity. A subject can belong to one account.", 409)
			return
		}
		jsonReply(w, true)
		return
	}
	if in.Action == "bind-mcp" {
		if s.mcp == nil || !exists || len(in.Subject) > 255 || strings.TrimSpace(in.Subject) != in.Subject {
			http.Error(w, "MCP is disabled, the account is unavailable, or the subject is invalid.", 400)
			return
		}
		if err := s.bindMCPIdentity(in.Name, in.Subject, actor.Name); err != nil {
			http.Error(w, "Could not save the MCP identity. A subject can belong to one account.", 409)
			return
		}
		jsonReply(w, true)
		return
	}
	first := len(s.state.Users) == 0
	user := User{Name: in.Name, Role: in.Role, Environment: in.Environment}
	switch in.Action {
	case "remove":
		if !exists || actor.Name == in.Name {
			http.Error(w, "Select another account to remove.", http.StatusBadRequest)
			return
		}
	case "add":
		if exists || !accountName.MatchString(in.Name) {
			http.Error(w, "Choose an available Dartex username.", http.StatusBadRequest)
			return
		}
		if in.Subject != "" {
			if s.sso == nil || !validSSOSubject(in.Subject) {
				http.Error(w, "Configure SSO and supply the exact issuer subject.", http.StatusBadRequest)
				return
			}
			user.SSOIssuer, user.SSOSubject = s.sso.issuer, in.Subject
		}
		if in.SSOOnly {
			if first || user.SSOSubject == "" || in.Password != "" {
				http.Error(w, "Create a local administrator first and supply an SSO subject for passwordless accounts.", http.StatusBadRequest)
				return
			}
			user.SSOOnly = true
			in.Password = randomKey()
		} else if len(in.Password) < 12 || len(in.Password) > 71 {
			http.Error(w, "Use a password of 12 to 71 bytes.", http.StatusBadRequest)
			return
		}
		if first && user.Role != "admin" {
			http.Error(w, "Create an administrator first.", http.StatusBadRequest)
			return
		}
		switch user.Role {
		case "admin":
			user.Environment = ""
		case "operator", "editor", "viewer":
			if _, valid := s.env(user.Environment); user.Environment != "" && !valid {
				http.Error(w, "Unknown environment.", http.StatusBadRequest)
				return
			}
		default:
			http.Error(w, "Invalid role.", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "Unknown account operation.", http.StatusBadRequest)
		return
	}

	before := s.state.Events
	s.state.record(actor.Name + " · " + in.Action + " account · " + in.Name)
	var firstToken string
	err := s.commit(func(tx core.App) error {
		if in.Action == "remove" {
			rec, err := accountByName(tx, in.Name)
			if err != nil {
				return err
			}
			return tx.Delete(rec)
		}
		collection, err := tx.FindCollectionByNameOrId(accounts)
		if err != nil {
			return err
		}
		if err := checkIdentityBinding(tx, user.Name, user.SSOIssuer, user.SSOSubject); err != nil {
			return err
		}
		rec := core.NewRecord(collection)
		setAccountFields(rec, user)
		rec.SetPassword(in.Password)
		if err := tx.Save(rec); err != nil {
			return err
		}
		if first {
			firstToken, err = rec.NewAuthToken()
		}
		return err
	})
	if err != nil {
		s.state.Events = before
		if errors.Is(err, errIdentityInUse) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, "Could not save the account.", http.StatusInternalServerError)
		return
	}
	if in.Action == "remove" {
		delete(s.state.Users, in.Name)
	} else {
		s.state.Users[in.Name] = user
	}
	if first {
		s.setSessionCookie(w, r, firstToken, sessionMaxAge)
	}
	jsonReply(w, true)
}

func (s *Server) bindSSOIdentity(name, subject, administrator string) error {
	user := s.state.Users[name]
	issuer := ""
	if subject != "" {
		issuer = s.sso.issuer
	}
	if user.SSOIssuer == issuer && user.SSOSubject == subject {
		return nil
	}
	user.SSOIssuer, user.SSOSubject = issuer, subject
	before := s.state.Events
	s.state.record(administrator + " · Updated console SSO identity for " + name)
	err := s.commit(func(tx core.App) error {
		if err := checkIdentityBinding(tx, name, issuer, subject); err != nil {
			return err
		}
		record, err := accountByName(tx, name)
		if err != nil {
			return err
		}
		record.Set("ssoissuer", issuer)
		record.Set("ssosubject", subject)
		record.RefreshTokenKey()
		return tx.Save(record)
	})
	if err != nil {
		s.state.Events = before
		return err
	}
	s.state.Users[name] = user
	return nil
}

func (s *Server) bindMCPIdentity(name, subject, administrator string) error {
	before := s.state.Events
	s.state.record(administrator + " · Updated MCP identity for " + name)
	err := s.commit(func(tx core.App) error {
		if err := checkIdentityBinding(tx, name, s.mcp.issuer, subject); err != nil {
			return err
		}
		record, err := accountByName(tx, name)
		if err != nil {
			return err
		}
		record.Set("mcpissuer", s.mcp.issuer)
		record.Set("mcpsubject", subject)
		return tx.Save(record)
	})
	if err != nil {
		s.state.Events = before
	}
	return err
}

var errIdentityInUse = errors.New("this issuer subject already belongs to a different Dartex account")

func checkIdentityBinding(app core.App, name, issuer, subject string) error {
	if subject == "" {
		return nil
	}
	_, err := app.FindFirstRecordByFilter(accounts,
		"username != {:name} && ((ssoissuer = {:issuer} && ssosubject = {:subject}) || (mcpissuer = {:issuer} && mcpsubject = {:subject}))",
		dbx.Params{"name": name, "issuer": issuer, "subject": subject})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return errIdentityInUse
}
