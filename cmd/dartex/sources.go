package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"dartex/internal/lab"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type Registration struct {
	Method, RoleARN, Region, TokenHash, Memory string
	Probe, Section                             string
	Issued, Revoked                            bool
	Reported                                   time.Time
}

func (r Registration) isHost() bool { return r.Method == "cron" || r.Method == "manual" }

func (r Registration) uploadOnly() bool { return r.isHost() || r.Method == "inventory" }

type Report struct {
	ID, Disk, Memory string
	At               time.Time
	Inventory        *lab.InventorySnapshot
}

func (s *Server) syncRegistrations() {
	_, fixtures := lab.Registry(os.Getenv("DARTEX_PREVIEW") == "1")
	s.instances = nil
	s.configured = map[string]bool{}
	for _, p := range fixtures {
		if _, active := s.env(p.Environment); active {
			s.instances = append(s.instances, p)
			s.configured[p.ID] = true
		}
	}
	var ids []string
	for id := range s.state.Registered {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		o := s.state.Sources[id]
		if _, ok := s.env(o.Environment); !ok {
			continue
		}
		reg := s.state.Registered[id]
		p := lab.Instance{ID: id, PluginID: o.PluginID, Target: o.Target, Environment: o.Environment, Source: o.Source, Host: o.Host}
		switch reg.Method {
		case "aws":
			p.Read = func(ctx context.Context) (lab.Result, error) { return cloudCount(ctx, id, reg) }
		case "health":
			target := s.healthTargets[reg.Probe]
			p.Read = func(ctx context.Context) (lab.Result, error) { return target.read(ctx, reg.Section+"/"+id) }
		case "mariadb":
			target := s.mariaDBTargets[reg.Probe]
			p.Read = func(ctx context.Context) (lab.Result, error) { return target.read(ctx, "datastores/"+id) }
		}
		s.configured[id] = true
		s.instances = append(s.instances, p)
	}
}

var rolePattern = regexp.MustCompile("^arn:aws:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+$")
var regionPattern = regexp.MustCompile("^[a-z]{2}-[a-z]+-[0-9]+$")

func (r Registration) trustedRole() bool {
	return rolePattern.MatchString(r.RoleARN) && r.RoleARN == os.Getenv("DARTEX_AWS_ROLE_ARN") && regionPattern.MatchString(r.Region) && r.Region == os.Getenv("DARTEX_AWS_REGION") && os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") != ""
}

// The deployer supplies an OIDC token file and pins the role and region.
// Read the projected token afresh each time. No cloud storage is used.
func cloudCount(ctx context.Context, id string, r Registration) (lab.Result, error) {
	denied := errors.New("AWS workload identity unavailable")
	if !r.trustedRole() {
		return lab.Result{}, denied
	}
	token, err := os.ReadFile(os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE"))
	if err != nil {
		return lab.Result{}, denied
	}
	client := sts.New(sts.Options{Region: r.Region, RetryMaxAttempts: 1})
	session, err := client.AssumeRoleWithWebIdentity(ctx, &sts.AssumeRoleWithWebIdentityInput{RoleArn: &r.RoleARN, RoleSessionName: aws.String("dartex-inventory"), DurationSeconds: aws.Int32(900), WebIdentityToken: aws.String(strings.TrimSpace(string(token)))})
	if err != nil || session.Credentials == nil {
		return lab.Result{}, denied
	}
	c := session.Credentials
	ctx, tlsState := lab.TraceTLS(ctx)
	storage := s3.New(s3.Options{Region: r.Region, RetryMaxAttempts: 1, Credentials: credentials.NewStaticCredentialsProvider(aws.ToString(c.AccessKeyId), aws.ToString(c.SecretAccessKey), aws.ToString(c.SessionToken))})
	pages := s3.NewListBucketsPaginator(storage, &s3.ListBucketsInput{MaxBuckets: aws.Int32(1000)})
	count := 0
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return lab.Result{}, denied
		}
		count += len(page.Buckets)
	}
	location := "Approved AWS S3 inventory"
	state := tlsState()
	if state != nil && state.ServerName != "" {
		location = "https://" + state.ServerName
	}
	return health("network/"+id, fmt.Sprintf("%d buckets visible to the configured role", count)).
		WithPQC(lab.HTTPPQC(location, state)), nil
}
func health(asset, summary string) lab.Result {
	return lab.Result{Summary: summary, Facts: []lab.Fact{{Asset: asset, Field: lab.Inventory, Text: summary}}}
}
func digest(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

var targetPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$")

func (s *Server) sourceAction(env lab.Environment, in action) (any, error) {
	if in.Action == "register" {
		target := s.healthTargets[in.Probe]
		database := s.mariaDBTargets[in.Probe]
		switch in.Method {
		case "health":
			if target.ID == "" {
				return nil, errors.New("Select an approved service health target.")
			}
			in.Target = target.Name
		case "mariadb":
			if database.ID == "" {
				return nil, errors.New("Select an approved MariaDB target.")
			}
			if os.Getenv(database.PasswordEnv) == "" {
				return nil, errors.New("Configure the MariaDB collector password in the server first.")
			}
			in.Target = database.Name
		}
		if !targetPattern.MatchString(in.Target) {
			return nil, errors.New("Use a short host name or label with letters, numbers, periods, hyphens or underscores.")
		}
		for _, o := range s.state.Sources {
			if o.Environment != env.ID {
				continue
			}
			prior := s.state.Registered[o.ID]
			if (in.Method == "health" || in.Method == "mariadb") && prior.Method == in.Method && prior.Probe == in.Probe {
				return nil, errors.New("This collector is already registered for the target in this environment.")
			}
			if !strings.EqualFold(o.Target, in.Target) {
				continue
			}
			healthChecks := in.Method == "health" && prior.Method == "health"
			sameDatastore := prior.Section == "datastores" && prior.Probe == in.Probe
			sharedDB := sameDatastore && ((in.Method == "mariadb" && prior.Method == "health") ||
				(in.Method == "health" && target.Section == "datastores" && prior.Method == "mariadb"))
			if !healthChecks && !sharedDB {
				return nil, errors.New("This target already exists in this environment.")
			}
		}
		id := "extra-" + randomKey()[:16]
		reg := Registration{Method: in.Method}
		o := Observation{ID: id, Environment: env.ID, Target: in.Target, Name: "Host capacity", Host: true, Enabled: true, PluginID: "capacity"}
		switch in.Method {
		case "cron", "manual":
			o.Source = map[string]string{"cron": "Host cron · HTTPS report", "manual": "Manual file upload"}[in.Method]
			if _, ok := s.state.Plugins[o.PluginID]; !ok {
				s.state.Plugins[o.PluginID] = true
			}
		case "aws":
			reg.RoleARN = in.RoleARN
			reg.Region = in.Region
			if !reg.trustedRole() {
				return nil, errors.New("Configure a matching server role, region and web identity token file first.")
			}
			o.Source = "AWS role · bucket count"
			o.PluginID = "aws"
			o.Name = "AWS"
			o.Host = false
		case "health":
			reg.Probe, reg.Section = target.ID, target.Section
			o.PluginID, o.Name, o.Host = serviceHealthPlugin, "Service health", false
			o.Source = map[string]string{"http": "HTTP health check", "tcp": "TCP reachability"}[target.Kind]
			if _, exists := s.state.Plugins[o.PluginID]; !exists {
				s.state.Plugins[o.PluginID] = true
			}
		case "mariadb":
			reg.Probe, reg.Section = database.ID, "datastores"
			o.PluginID, o.Name, o.Host = mariaDBPlugin, "MariaDB", false
			o.Source = "Read-only SQL metadata"
			if _, exists := s.state.Plugins[o.PluginID]; !exists {
				s.state.Plugins[o.PluginID] = true
			}
		case "inventory":
			o.PluginID, o.Name, o.Host = inventoryPlugin, "Asset inventory", false
			o.Source = "User and container inventory upload"
			if _, exists := s.state.Plugins[o.PluginID]; !exists {
				s.state.Plugins[o.PluginID] = true
			}
		default:
			return nil, errors.New("Choose a supported source method.")
		}
		s.state.Registered[id] = reg
		s.state.Sources[id] = o
		s.syncRegistrations()
		return map[string]string{"ID": id}, nil
	}
	id := in.ID
	reg, ok := s.state.Registered[id]
	o := s.state.Sources[id]
	if !ok || !reg.uploadOnly() || env.ID != o.Environment {
		return nil, errors.New("Unknown report source.")
	}
	if in.Action == "revoke" && reg.isHost() {
		reg.TokenHash = ""
		reg.Revoked = true
		s.state.Registered[id] = reg
		o.Enabled = false
		s.state.Sources[id] = o
		s.invalidate(id)
		return true, nil
	}
	if !s.available(id) {
		return nil, errors.New("Resume this source and its plugin before continuing.")
	}
	if in.Action == "issue" && reg.Method == "cron" {
		key := randomKey()
		reg.TokenHash = digest(key)
		reg.Revoked = false
		s.state.Registered[id] = reg
		return map[string]string{"Token": key}, nil
	}
	if in.Action != "upload" || in.Report == nil || reg.Revoked {
		return nil, errors.New("Report unavailable or access revoked.")
	}
	return true, s.accept(env, id, *in.Report, "Upload")
}
func (s *Server) accept(env lab.Environment, id string, v Report, trigger string) error {
	reg := s.state.Registered[id]
	o := s.state.Sources[id]
	if id != v.ID || v.At.After(time.Now().Add(2*time.Minute)) || time.Since(v.At) > 24*time.Hour || !v.At.After(reg.Reported) {
		return errors.New("Invalid, expired or duplicate report. Check the selected source and synchronize both clocks. Server time is " + now() + ".")
	}
	if reg.Method == "inventory" {
		if v.Disk != "" || v.Memory != "" {
			return errors.New("Inventory reports only describe hosts and user accounts.")
		}
		result, err := inventoryResult(v.Inventory)
		if err != nil {
			return err
		}
		o.Result = result
	} else {
		valid := func(value string) bool { return value == "ok" || value == "low" || value == "critical" }
		if v.Inventory != nil || !valid(v.Disk) {
			return errors.New("Enter a valid capacity report for this host.")
		}
		if v.Memory != "" {
			if s.state.Analysis[env.ID].FollowUp != id || !valid(v.Memory) {
				return errors.New("No matching memory check requested.")
			}
			reg.Memory = v.Memory
		}
		summary := "Disk space · " + v.Disk
		if reg.Memory != "" {
			summary += " · Last memory check · " + reg.Memory
		}
		o.Result = health("hosts/"+id, summary)
	}
	s.pqcEvidence().apply(env.ID, id, &o.Result)
	reg.Reported = v.At
	o.Observed = v.At.UTC().Format(time.RFC3339Nano)
	o.NeedsRefresh = false
	o.Calls++
	s.state.Registered[id] = reg
	s.state.Sources[id] = o
	s.state.LastRun = now()
	return s.complete(env, trigger, nil)
}
func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	var v Report
	if !decodeInput(w, r, &v, 1024) {
		return
	}
	s.Lock()
	defer s.Unlock()
	reg := s.state.Registered[v.ID]
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || reg.Method != "cron" || reg.Revoked || subtle.ConstantTimeCompare([]byte(reg.TokenHash), []byte(digest(key))) != 1 || !s.available(v.ID) {
		http.Error(w, "Report rejected.", 403)
		return
	}
	if s.running {
		http.Error(w, "Busy. Retry later.", 409)
		return
	}
	env, _ := s.env(s.state.Sources[v.ID].Environment)
	before, _ := json.Marshal(s.state)
	if err := s.accept(env, v.ID, v, "Direct"); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if s.save() != nil {
		s.state = State{}
		json.Unmarshal(before, &s.state)
		s.state.Stopped = true
		http.Error(w, "Unable to save.", 500)
		return
	}
	s.analyzePending()
	jsonReply(w, true)
}

//go:embed capacity.py
var collector string

//go:embed ctfd_inventory.py
var inventoryCollector string

func (s *Server) script(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	u := s.actor(r)
	id := r.URL.Query().Get("id")
	env := s.state.Sources[id].Environment
	reg := s.state.Registered[id]
	follow := r.URL.Query().Get("check") == "memory"
	if (u.Role != "admin" && u.Role != "operator") || !u.allows(env) || !s.available(id) || !reg.uploadOnly() || reg.Revoked || (reg.Method == "inventory" && follow) || (follow && s.state.Analysis[env].FollowUp != id) {
		http.Error(w, "Check unavailable.", 403)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Disposition", "attachment; filename=dartex-"+id+".py")
	if reg.Method == "inventory" {
		fmt.Fprint(w, strings.ReplaceAll(inventoryCollector, "__SOURCE_ID__", id))
		return
	}
	fmt.Fprint(w, strings.NewReplacer("__SOURCE_ID__", id, "__CHECK_MEMORY__", map[bool]string{true: "True", false: "False"}[follow], "__DIRECT__", map[bool]string{true: "True", false: "False"}[reg.Method == "cron" && !follow]).Replace(collector))
}
