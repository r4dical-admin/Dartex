package main

import (
	"strings"

	"github.com/pocketbase/pocketbase/core"
)

const (
	workspaces    = "dartex_workspaces"
	environments  = "dartex_environments"
	plugins       = "dartex_plugins"
	sources       = "dartex_sources"
	registrations = "dartex_registrations"
	schedules     = "dartex_schedules"
	reviews       = "dartex_reviews"
	endpoints     = "dartex_endpoints"
	runs          = "dartex_runs"
	events        = "dartex_events"
	accounts      = "dartex_accounts"
	wikiRevisions = "dartex_wiki_revisions"
	wikiFiles     = "dartex_wiki_files"
	mcpRuns       = "dartex_mcp_runs"
)

func init() {
	core.AppMigrations.Register(createCollections, nil, "2026122801_dartex_collections")
	core.AppMigrations.Register(addEnvironmentManagement, nil, "2026122802_environment_management")
	core.AppMigrations.Register(addInferenceHeader, nil, "2026122803_inference_header")
	core.AppMigrations.Register(addMCPStorage, nil, "2026123001_mcp")
	core.AppMigrations.Register(addConsoleSSO, nil, "2026123002_console_sso")
	core.AppMigrations.Register(addAlertingSettings, nil, "2027010201_wiki_alerting")
}

// Every collection is internal. The default nil API rules keep raw records,
// including auth and file records, behind the Dartex authorization handlers.
func createCollections(app core.App) error {
	collections := []*core.Collection{
		baseCollection(workspaces, fields("LastRun Access Incident", "Enabled Stopped", "", "")),
		baseCollection(environments, fields("Name Description Revision Updated", "", "", "")),
		baseCollection(plugins, fields("", "Enabled", "", "")),
		baseCollection(sources, fields("Name Source PluginID Environment Target Observed Failure", "Host Enabled NeedsRefresh", "Calls", "Result")),
		baseCollection(registrations, fields("Method RoleARN Region TokenHash Memory Reported", "Revoked", "", "")),
		baseCollection(schedules, append(fields("Environment Last Outcome", "Enabled", "Minutes", "Instances"), &core.DateField{Name: "next"})),
		baseCollection(reviews, append(fields("Status LastAttempt LastPublication Summary FollowUp", "", "Attempts", "Last Published PublishedText Pending"), &core.DateField{Name: "retryat"})),
		baseCollection(endpoints, fields("URL Model", "UseKey", "Timeout", "")),
		baseCollection(runs, fields("At Environment Trigger Outcome Revision", "", "", "Changes Failures")),
		baseCollection(events, fields("At Detail", "", "", "")),
		baseCollection(wikiRevisions, fields("Environment Parent Message", "", "", "Files")),
		baseCollection(wikiFiles, []core.Field{&core.FileField{Name: "data", Required: true, Protected: true, MaxSize: maxWikiFile}}),
		accountCollection(),
	}
	for _, collection := range collections {
		switch collection.Name {
		case sources, runs, wikiRevisions:
			collection.AddIndex(collection.Name+"_environment", false, "environment", "")
		case schedules:
			collection.AddIndex(collection.Name+"_due", false, "enabled, next", "")
		}
		if err := app.Save(collection); err != nil {
			return err
		}
	}
	return nil
}

func baseCollection(name string, columns []core.Field) *core.Collection {
	c := core.NewBaseCollection(name)
	c.Fields.Add(&core.TextField{Name: "key", Required: true})
	c.Fields.Add(columns...)
	c.AddIndex(name+"_key", true, "key", "")
	return c
}

func fields(text, boolean, integer, structured string) []core.Field {
	var result []core.Field
	for _, name := range strings.Fields(strings.ToLower(text)) {
		result = append(result, &core.TextField{Name: name})
	}
	for _, name := range strings.Fields(strings.ToLower(boolean)) {
		result = append(result, &core.BoolField{Name: name})
	}
	for _, name := range strings.Fields(strings.ToLower(integer)) {
		result = append(result, &core.NumberField{Name: name, OnlyInt: true})
	}
	for _, name := range strings.Fields(strings.ToLower(structured)) {
		result = append(result, &core.JSONField{Name: name})
	}
	return result
}

func accountCollection() *core.Collection {
	c := core.NewAuthCollection(accounts)
	c.Fields.GetByName(core.FieldNameEmail).(*core.EmailField).Required = false
	c.Fields.Add(
		&core.TextField{Name: "username", Required: true, Min: 2, Max: 64, Pattern: accountName.String()},
		&core.SelectField{Name: "role", Required: true, MaxSelect: 1, Values: []string{"admin", "operator", "editor", "viewer"}},
		&core.TextField{Name: "environment"},
	)
	c.AddIndex(accounts+"_username", true, "username", "")
	c.PasswordAuth.Enabled = true
	c.PasswordAuth.IdentityFields = []string{"username"}
	c.AuthToken.Duration = 8 * 60 * 60
	return c
}

func addEnvironmentManagement(app core.App) error {
	collection, err := app.FindCollectionByNameOrId(environments)
	if err != nil {
		return err
	}
	collection.Fields.Add(&core.BoolField{Name: "archived"})
	if err := app.Save(collection); err != nil {
		return err
	}
	collection, err = app.FindCollectionByNameOrId(registrations)
	if err != nil {
		return err
	}
	collection.Fields.Add(&core.TextField{Name: "probe"}, &core.TextField{Name: "section"})
	return app.Save(collection)
}

func addInferenceHeader(app core.App) error {
	collection, err := app.FindCollectionByNameOrId(endpoints)
	if err != nil {
		return err
	}
	collection.Fields.Add(
		&core.TextField{Name: "headername", Max: 64},
		&core.TextField{Name: "headervalue", Max: 1024},
	)
	return app.Save(collection)
}

func addMCPStorage(app core.App) error {
	users, err := app.FindCollectionByNameOrId(accounts)
	if err != nil {
		return err
	}
	users.Fields.Add(&core.TextField{Name: "mcpissuer", Max: 2048}, &core.TextField{Name: "mcpsubject", Max: 255})
	users.AddIndex(accounts+"_mcp_identity", true, "mcpissuer, mcpsubject", "mcpsubject != ''")
	if err := app.Save(users); err != nil {
		return err
	}
	runs := baseCollection(mcpRuns, fields("Environment Asset Requested Finished Outcome", "", "", "Collectors Changes Failures Skipped Evidence"))
	return app.Save(runs)
}

func addConsoleSSO(app core.App) error {
	users, err := app.FindCollectionByNameOrId(accounts)
	if err != nil {
		return err
	}
	users.Fields.Add(
		&core.TextField{Name: "ssoissuer", Max: 2048},
		&core.TextField{Name: "ssosubject", Max: 255},
		&core.BoolField{Name: "ssoonly"},
	)
	users.AddIndex(accounts+"_sso_identity", true, "ssoissuer, ssosubject", "ssosubject != ''")
	return app.Save(users)
}

func addAlertingSettings(app core.App) error {
	endpoint, err := app.FindCollectionByNameOrId(endpoints)
	if err != nil {
		return err
	}
	endpoint.Fields.Add(&core.BoolField{Name: "alerting"})
	if err := app.Save(endpoint); err != nil {
		return err
	}
	review, err := app.FindCollectionByNameOrId(reviews)
	if err != nil {
		return err
	}
	review.Fields.Add(&core.BoolField{Name: "alertingpending"}, &core.TextField{Name: "alertingstatus"})
	return app.Save(review)
}
