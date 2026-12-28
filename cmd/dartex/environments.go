package main

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"dartex/internal/lab"
)

var environmentID = regexp.MustCompile("^[a-z][a-z0-9]*(-[a-z0-9]+)*$")
var nonSlug = regexp.MustCompile("[^a-z0-9]+")

func (s *Server) loadEnvironmentCatalog() {
	if s.catalog == nil {
		s.catalog = map[string]environmentRecord{}
	}
	preview := os.Getenv("DARTEX_PREVIEW") == "1" || s.state.Revisions["preview"] != "" || s.state.Updated["preview"] != ""
	fixtures, _ := lab.Registry(preview)
	for _, env := range fixtures {
		if _, exists := s.catalog[env.ID]; !exists {
			s.catalog[env.ID] = environmentRecord{Name: env.Name, Description: env.Description}
		}
	}
	s.refreshEnvironments()
}

func (s *Server) refreshEnvironments() {
	s.environments = s.listEnvironments(false)
}

func (s *Server) listEnvironments(archived bool) []lab.Environment {
	result := []lab.Environment{}
	for id, record := range s.catalog {
		if record.Archived != archived || (id == "preview" && os.Getenv("DARTEX_PREVIEW") != "1") {
			continue
		}
		result = append(result, lab.Environment{ID: id, Name: record.Name, Description: record.Description})
	}
	slices.SortFunc(result, func(a, b lab.Environment) int { return strings.Compare(a.ID, b.ID) })
	return result
}

func validEnvironmentText(value string, max int) bool {
	return utf8.RuneCountInString(value) <= max && strings.IndexFunc(value, unicode.IsControl) < 0
}

func (s *Server) manageEnvironment(w http.ResponseWriter, r *http.Request) {
	var input struct{ Action, ID, Name, Description string }
	if !decodeInput(w, r, &input, 4096) {
		return
	}
	s.Lock()
	defer s.Unlock()
	actor := s.actor(r)
	if actor.Role != "admin" {
		http.Error(w, "Administrator required.", http.StatusForbidden)
		return
	}
	if s.running {
		http.Error(w, "Wait for the active collection to finish.", http.StatusConflict)
		return
	}
	id := strings.TrimSpace(input.ID)
	name, description := strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)
	if input.Action == "create" && id == "" {
		id = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	}
	if len(id) > 48 || !environmentID.MatchString(id) {
		http.Error(w, "Enter an environment ID starting with a letter, with up to 48 lowercase letters, digits, or hyphens.", http.StatusBadRequest)
		return
	}
	old, exists := s.catalog[id]
	current := old
	switch input.Action {
	case "create":
		if exists || id == "lab" || id == "preview" {
			http.Error(w, "This environment ID is already in use.", http.StatusConflict)
			return
		}
		if name == "" || !validEnvironmentText(name, 100) || !validEnvironmentText(description, 500) {
			http.Error(w, "Enter a name of up to 100 characters and an optional description of up to 500 characters.", http.StatusBadRequest)
			return
		}
		current = environmentRecord{Name: name, Description: description}
	case "remove", "restore":
		if !exists || (id == "preview" && os.Getenv("DARTEX_PREVIEW") != "1") {
			http.NotFound(w, r)
			return
		}
		current.Archived = input.Action == "remove"
		if current.Archived == old.Archived {
			jsonReply(w, lab.Environment{ID: id, Name: current.Name, Description: current.Description})
			return
		}
	default:
		http.Error(w, "Unknown environment operation.", http.StatusBadRequest)
		return
	}
	priorEvents := s.state.Events
	priorSchedule, hasSchedule := s.state.Schedules[id]
	s.catalog[id] = current
	if current.Archived && hasSchedule {
		schedule := priorSchedule
		schedule.Enabled = false
		s.state.Schedules[id] = schedule
	}
	s.state.record(fmt.Sprintf("%s · %s environment · %s", actor.Name, input.Action, id))
	if err := s.save(); err != nil {
		if exists {
			s.catalog[id] = old
		} else {
			delete(s.catalog, id)
		}
		if hasSchedule {
			s.state.Schedules[id] = priorSchedule
		}
		s.state.Events = priorEvents
		http.Error(w, "Could not save the environment.", http.StatusServiceUnavailable)
		return
	}
	if current.Archived && s.analyzing == id {
		s.cancelReview()
	}
	s.refreshEnvironments()
	s.syncRegistrations()
	jsonReply(w, lab.Environment{ID: id, Name: current.Name, Description: current.Description})
}
