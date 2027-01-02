package wiki

import "dartex/internal/lab"

type Section struct {
	ID, Title string
}

var Sections = []Section{
	{"clusters", "Clusters"},
	{"hosts", "Hosts"},
	{"users", "Users"},
	{"datastores", "Datastores"},
	{"services", "Services and systems"},
	{"network", "Network and environment services"},
}

type Field struct {
	ID    lab.Field
	Title string
}

var Fields = []Field{
	{lab.Auth, "Configured authentication"},
	{lab.Users, "Configured users and groups"},
	{lab.Logs, "Accounts seen in logs · last 30 days"},
	{lab.Accounts, "Configured service accounts"},
	{lab.Trust, "Trusted SSH keys and other credentials"},
	{lab.Jobs, "Scheduled jobs and run-as identities"},
	{lab.Services, "Running services and declared workloads"},
	{lab.Software, "Non-default software"},
	{lab.Access, "Service accounts and resources it can access"},
	{lab.Inventory, "Other inventory"},
}

type Mitigation struct {
	Action, Impact, Verify string
}

type Link struct {
	Target, Label string
}

type Page struct {
	ID, Title, Purpose, Parent string
	Links                      []Link
	Mitigations                []Mitigation
	Facts                      []Evidence
	Alerting                   *AlertingReview `json:",omitempty"`
}

func page(id, title, purpose, parent string, options ...Mitigation) Page {
	return Page{ID: id, Title: title, Purpose: purpose, Parent: parent, Mitigations: options}
}

func option(action, impact, verify string) Mitigation {
	return Mitigation{Action: action, Impact: impact, Verify: verify}
}

func relate(pages map[string]Page, a, b, forward, reverse string) {
	for _, edge := range []struct{ from, to, label string }{{a, b, forward}, {b, a, reverse}} {
		p := pages[edge.from]
		p.Links = append(p.Links, Link{edge.to, edge.label})
		pages[edge.from] = p
	}
}

// The catalog describes declared fixture inventory, containment and topology.
// Collectors attest current configuration separately. A catalog link is never
// proof of granted access.
func Catalog(env lab.Environment) map[string]Page {
	const overview = "overview"
	const edge = "hosts/edge-01"
	pages := map[string]Page{
		overview: page(overview, env.Name, env.Description, "",
			option("Contain an affected asset within its environment.", "Check cross-environment dependencies before changing a shared control.", "Confirm access was removed at the intended scope and test critical services.")),
	}
	if env.ID == "preview" {
		pages[edge] = page(edge, "edge-01", "Serves the static project site in this environment.", overview,
			option("Take this proxy out of service.", "The preview URL becomes unavailable.", "Restore the approved proxy configuration and confirm the website responds."))
		pages["services/website"] = page("services/website", "Static website", "Publishes the preview copy of Dartex.", overview,
			option("Replace the served files with a known-good revision.", "The preview will show that revision until the fix is deployed.", "Test the homepage and the wiki links."))
		relate(pages, edge, "services/website", "Serves", "Hosted by")
		return pages
	}

	if env.ID != "lab" {
		return pages
	}
	add := func(p Page) { pages[p.ID] = p }
	add(page("clusters/reporting-kubernetes", "Reporting Kubernetes", "Stores the reporting workload definition. The lab runs only its control plane.", overview,
		option("Limit a compromised Kubernetes identity at its namespace.", "A change to shared bindings can interrupt controllers and scheduled workloads.", "Review the affected bindings and verify healthy API and workload access.")))
	add(page("hosts/kube-01", "kube-01", "Runs the API server and its backing etcd for the lab cluster.", "clusters/reporting-kubernetes",
		option("Restrict access to the affected control-plane host.", "This single control plane has no failover. Kubernetes API checks may stop.", "Confirm the cluster API is healthy and its approved identities can still connect.")))
	add(page("hosts/app-01", "app-01", "Runs the Reports application and saves its output locally.", overview,
		option("Isolate the application host.", "Both web routes depend on this host. Reports will stop refreshing.", "Verify isolation, restore from an approved image, then test both routes.")))
	add(page("hosts/db-01", "db-01", "Hosts the orders PostgreSQL service.", overview,
		option("Restrict access from the affected client to PostgreSQL.", "Clients within scope lose access, including Reports if its client is included.", "Verify the client is blocked and test authorized database consumers.")))
	add(page(edge, "edge-01", "Serves the primary reporting route through NGINX.", overview,
		option("Take NGINX out of rotation.", "The Apache route can continue if the app and database are healthy.", "Validate Apache first, then confirm traffic is off NGINX.")))
	add(page("hosts/edge-02", "edge-02", "Runs the alternate reporting route through Apache.", overview,
		option("Take Apache out of rotation.", "The alternate route is lost. The primary NGINX route is separate.", "Confirm the NGINX route still returns a fresh report.")))
	add(page("users/alex", "Alex", "Reporting user in the lab directory.", overview,
		option("Suspend the user's Reports assignment.", "Alex can lose access to Reports. The application uses a separate PostgreSQL role.", "Verify the assignment and any active sessions in the directory.")))
	add(page("users/report-reader", "report-reader", "Database login used by Reports to read daily totals.", "datastores/orders",
		option("Prevent new logins for the role.", "Existing sessions stay open. Reports will fail when it next connects.", "Check active sessions and verify a new connection is refused."),
		option("End a confirmed session.", "Its current work stops. Reports can reconnect if login remains enabled.", "Confirm session identity and verify the session ended."),
		option("Withdraw the daily_totals read grant.", "Both routes return HTTP 403. Previously saved reports can remain on disk.", "Check the grant and both routes. After approved restoration, confirm a fresh local report.")))
	add(page("users/report-auditor", "report-auditor", "Control role for the lab's database grant check.", "datastores/orders",
		option("Remove a newly introduced grant.", "Confirm the role’s actual consumers before changing permissions.", "Verify access to the affected table with a read-only catalog check.")))
	add(page("users/reports-k8s", "reports (Kubernetes)", "Service account declared by the Reporting Kubernetes workload.", "clusters/reporting-kubernetes",
		option("Restrict a binding for the service account.", "Workloads and scheduled jobs using it could lose access.", "Review the service account’s bindings and confirm required workload operations still work.")))
	add(page("users/app-inventory", "inventory on app-01", "Local SSH identity used for the read-only app metadata check.", "hosts/app-01",
		option("Remove the affected inventory SSH key.", "SSH evidence collection for app-01 stops until a replacement is approved.", "Test the replacement key and confirm the removed fingerprint cannot authenticate.")))
	add(page("users/edge-inventory", "inventory on edge-01", "Local SSH identity used for the proxy host check.", edge,
		option("Remove the affected inventory SSH key.", "The Linux check for edge-01 loses access. The HTTP proxy check can continue.", "Verify the new pinned SSH check and the NGINX route.")))
	add(page("datastores/orders", "orders PostgreSQL", "Stores the daily_totals table used by Reports.", overview,
		option("Narrow the read grant.", "Both routes rely on Reports reading daily_totals.", "Confirm database access and both report routes independently.")))
	add(page("datastores/local-reports", "Local report volume", "Holds the most recent saved report on the app host.", "hosts/app-01",
		option("Restrict read access to existing report files.", "Existing report files can remain readable after database containment.", "Verify file access and ensure the authorized process can still refresh reports.")))
	add(page("services/reports", "Reports", "Reads daily order totals and writes a new report to the local volume.", "hosts/app-01",
		option("Pause report generation.", "Both entry routes stop producing fresh reports.", "Record the last good report and test generation before resuming.")))
	add(page("services/reporting-workload", "Reports (Kubernetes declaration)", "Declares a Deployment and Service for Reports. The lab’s live app runs outside the cluster.", "clusters/reporting-kubernetes",
		option("Pause the affected workload or job.", "Scheduled or deployed work at that scope stops. The separate lab app has its own runtime.", "Check the deployment and job configuration before restoring it.")))
	add(page("services/nginx", "NGINX", "Proxies the primary route to Reports.", edge,
		option("Disable the affected route.", "The primary reporting URL stops working.", "Verify clients can reach the approved alternate route.")))
	add(page("services/apache", "Apache", "Proxies the alternate route to Reports.", "hosts/edge-02",
		option("Disable the affected route.", "The alternate reporting URL stops working.", "Confirm the primary route still works.")))
	add(page("network/okta", "Okta emulator", "Supplies Reporting group membership and Reports application assignments.", overview,
		option("Remove an affected directory assignment.", "Users within scope lose the assignment. Database role changes are handled independently.", "Confirm the directory state and check active sessions separately.")))
	add(page("network/dns", "Cloudflare DNS fixture", "Publishes the reporting name used by the synthetic environment.", overview,
		option("Withdraw an affected DNS route.", "Resolvers may continue to serve cached answers.", "Confirm the authoritative and client-side answers after the applicable TTL.")))
	add(page("network/aws", "AWS Emulator", "Supplies read-only inventory. It is outside the reporting request path.", overview,
		option("Pause inventory collection.", "AWS inventory evidence ages. Report generation uses local storage.", "Verify report generation and restore inventory collection when ready.")))

	for _, e := range []struct{ a, b, forward, reverse string }{
		{edge, "services/nginx", "Runs", "Runs on"},
		{"hosts/edge-02", "services/apache", "Runs", "Runs on"},
		{"hosts/db-01", "datastores/orders", "Hosts", "Hosted by"},
		{"services/reports", "datastores/orders", "Reads from", "Used by"},
		{"services/reports", "datastores/local-reports", "Writes to", "Written by"},
		{"services/reports", "users/report-reader", "Connects as", "Used by"},
		{"services/reports", "services/nginx", "Reached through", "Proxies to"},
		{"services/reports", "services/apache", "Reached through", "Proxies to"},
		{"services/reports", "services/reporting-workload", "Declared separately as", "Corresponds to"},
		{"services/reports", "users/alex", "Directory assignment", "Assigned application"},
		{"services/reporting-workload", "users/reports-k8s", "Declares identity", "Declared by"},
		{"network/dns", "services/nginx", "Routes to", "DNS route"},
		{"network/okta", "users/alex", "Manages", "Managed by"},
	} {
		relate(pages, e.a, e.b, e.forward, e.reverse)
	}
	return pages
}
