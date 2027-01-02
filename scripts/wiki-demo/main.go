// Generate the public wiki exclusively from authored synthetic data. This
// command never reads the console, collector credentials, or local wiki.
package main

import (
	"dartex/internal/lab"
	"dartex/internal/wiki"
	"dartex/web"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	environments, _ := lab.Registry(true)
	snapshots := map[string]wiki.Snapshot{}
	for _, env := range environments {
		sources := reporting()
		if env.ID == "preview" {
			sources = []wiki.Source{
				source("preview-nginx", "NGINX", "Website preview",
					fact("services/website", lab.Services, "NGINX served the project website.")),
			}
		}
		snapshot := wiki.Build(env, "", sources)
		if env.ID == "lab" {
			snapshot.SetAlerting(exampleAlerts(snapshot))
		}
		snapshots[env.ID] = snapshot
	}
	output, err := json.MarshalIndent(struct {
		Environments []lab.Environment
		Snapshots    map[string]wiki.Snapshot
	}{environments, snapshots}, "", "  ")
	must(err)
	must(os.WriteFile("website/wiki-demo.json", append(output, '\n'), 0644))
	for _, filename := range []string{"wiki-reader.js", "wiki-reader.css"} {
		body, err := web.Assets.ReadFile(filename)
		must(err)
		must(os.WriteFile(filepath.Join("website", filename), body, 0644))
	}
}

func exampleAlerts(snapshot wiki.Snapshot) map[string]wiki.AlertingReview {
	evidence := func(pageID, sourceID string, field lab.Field, id string) wiki.AlertEvidence {
		page := snapshot.Pages[pageID]
		for _, fact := range page.Facts {
			if fact.Source == sourceID && fact.Field == field {
				return wiki.AlertEvidence{ID: id, Page: page.ID, PageTitle: page.Title, Source: sourceID,
					Plugin: snapshot.Sources[sourceID].Plugin, Field: string(field), Text: fact.Text}
			}
		}
		panic("missing sample alert evidence for " + pageID)
	}
	return map[string]wiki.AlertingReview{
		"overview": {
			Status: wiki.AlertingReviewed, CoverageGap: "Verify that the directory audit stream records group membership changes.",
			Recommendations: []wiki.AlertRecommendation{{
				Title: "Watch for unapproved Reporting group changes", Severity: "medium",
				Signal: "Directory audit events for the Reporting group", Condition: "A membership change has no matching approved access request.",
				Rationale: "The directory inventory establishes which membership the responder should verify.",
				Evidence:  []wiki.AlertEvidence{evidence("overview", "okta", lab.Users, "e1")},
			}},
		},
		"hosts/app-01": {
			Status: wiki.AlertingReviewed, CoverageGap: "The sample covers one command. Collect SSH authentication events to monitor the rest of the host.",
			Recommendations: []wiki.AlertRecommendation{{
				Title: "Watch for changes to the SSH inventory identity", Severity: "medium",
				Signal:    "Local account configuration and the inventory command activity log",
				Condition: "The configured inventory account changes without approval, or the command log records a different account.",
				Rationale: "Both the configured account and the observed inventory activity identify the expected SSH identity.",
				Evidence: []wiki.AlertEvidence{evidence("hosts/app-01", "linux", lab.Users, "e1"),
					evidence("hosts/app-01", "linux", lab.Logs, "e2")},
			}},
		},
		"users/report-reader": {
			Status: wiki.AlertingReviewed, CoverageGap: "Session evidence is unavailable in this example. Verify that PostgreSQL connection logs include the role and client identity before enabling the alert.",
			Recommendations: []wiki.AlertRecommendation{{
				Title: "Watch for unexpected report-reader logins", Severity: "high",
				Signal:    "PostgreSQL connection audit events for report-reader",
				Condition: "A successful report-reader login comes from outside the reporting app's approved clients.",
				Rationale: "The role can log in and read daily totals. A new client warrants an access review.",
				Evidence: []wiki.AlertEvidence{evidence("users/report-reader", "postgresql", lab.Auth, "e1"),
					evidence("users/report-reader", "postgresql", lab.Access, "e2")},
			}},
		},
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func source(id, plugin, target string, facts ...lab.Fact) wiki.Source {
	return wiki.Source{ID: id, Plugin: plugin, Target: target, Status: "Synthetic example", Facts: facts}
}

func fact(asset string, field lab.Field, description string, related ...string) lab.Fact {
	entry := lab.Fact{Asset: asset, Field: field, Text: description}
	if len(related) != 0 {
		entry.Link = related[0]
	}
	return entry
}

func reporting() []wiki.Source {
	return []wiki.Source{
		source("linux", "Linux / SSH", "app-01",
			fact("hosts/app-01", lab.Auth, "SSH public-key authentication is configured for the inventory command."),
			fact("hosts/app-01", lab.Users, "inventory is the local account allowed to run this SSH command.", "users/app-inventory"),
			fact("hosts/app-01", lab.Logs, "inventory appeared in the authorized inventory command activity log. This sample only covers that account and command.", "users/app-inventory"),
			fact("hosts/app-01", lab.Trust, "One inventory public key is allowed for the restricted command. The public demo omits the fingerprint."),
			fact("hosts/app-01", lab.Services, "The Reports application runs on this host.", "services/reports"),
			fact("hosts/app-01", lab.Software, "Dartex Reports is installed.", "services/reports"),
			fact("hosts/app-01", lab.Access, "The application connects to orders as report-reader.", "users/report-reader"),
			fact("users/app-inventory", lab.Auth, "Public key for the authorized inventory command.", "hosts/app-01"),
			fact("users/app-inventory", lab.Logs, "inventory appeared in the command activity log for app-01.", "hosts/app-01"),
			fact("services/reports", lab.Accounts, "Reports uses the configured report-reader database role.", "users/report-reader")),
		source("linux-edge", "Linux / SSH", "edge-01",
			fact("hosts/edge-01", lab.Auth, "SSH public-key authentication is configured for inventory."),
			fact("hosts/edge-01", lab.Users, "One restricted inventory account is configured.", "users/edge-inventory"),
			fact("hosts/edge-01", lab.Logs, "inventory appeared in the restricted host inventory command log.", "users/edge-inventory")),
		source("postgresql", "PostgreSQL", "orders",
			fact("datastores/orders", lab.Auth, "The inventory connection uses PostgreSQL password authentication."),
			fact("datastores/orders", lab.Users, "report-reader and report-auditor are configured."),
			fact("datastores/orders", lab.Accounts, "Reports connects as report-reader.", "users/report-reader"),
			fact("datastores/orders", lab.Access, "report-reader can read daily_totals.", "users/report-reader"),
			fact("users/report-reader", lab.Auth, "The PostgreSQL role can log in."),
			fact("users/report-reader", lab.Access, "SELECT on daily_totals is granted. Session evidence is unavailable.", "datastores/orders"),
			fact("users/report-auditor", lab.Access, "The control role has no SELECT grant on daily_totals.", "datastores/orders")),
		source("kubernetes", "Kubernetes", "Reporting Kubernetes",
			fact("clusters/reporting-kubernetes", lab.Auth, "The Kubernetes API uses lab bearer tokens over TLS."),
			fact("clusters/reporting-kubernetes", lab.Accounts, "The reports Deployment declares a service account.", "users/reports-k8s"),
			fact("clusters/reporting-kubernetes", lab.Jobs, "The suspended reports-refresh CronJob is scheduled for 05:00 UTC and runs as reports.", "users/reports-k8s"),
			fact("services/reporting-workload", lab.Jobs, "The reports-refresh template runs as the reports service account.", "users/reports-k8s"),
			fact("services/reporting-workload", lab.Services, "A Deployment and Service are declared. The lab has no scheduled pod.")),
		source("okta", "Okta", "Reporting directory",
			fact("overview", lab.Users, "The Reporting group contains Alex in the lab directory.", "users/alex"),
			fact("network/okta", lab.Users, "Reporting membership and Reports assignment are checked separately.", "users/alex"),
			fact("users/alex", lab.Access, "Alex has a Reports assignment. Session activity is unverified.", "services/reports")),
		source("nginx", "NGINX", "edge-01", fact("services/nginx", lab.Services, "The primary route forwards to Reports.", "services/reports")),
		source("apache", "Apache", "edge-02", fact("services/apache", lab.Services, "The alternate route forwards to Reports.", "services/reports")),
		source("cloudflare", "Cloudflare MCP", "example.test", fact("network/dns", lab.Inventory, "reports.example.test points to NGINX in the test DNS zone.", "services/nginx")),
		source("aws", "AWS Emulator", "S3", fact("network/aws", lab.Inventory, "The read-only list returned no buckets.")),
	}
}
