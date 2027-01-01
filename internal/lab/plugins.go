package lab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/ssh"
)

type Result struct {
	Summary string
	// Proof is a normalized observation for the named synthetic resource.
	Proof     bool
	Facts     []Fact
	Inventory *InventorySnapshot `json:",omitempty"`
	PQC       []PQCSurface       `json:",omitempty"`
}

func result(summary string, proof bool, facts ...Fact) Result {
	return Result{Summary: summary, Proof: proof, Facts: facts}
}

var unexpected = errors.New("unexpected lab response")
var httpClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func host(ctx context.Context) (Result, error) {
	return readHost(ctx, "/ssh", "sample:22", "app-01")
}

func edge(ctx context.Context) (Result, error) {
	return readHost(ctx, "/edge-ssh", "nginx:22", "edge-01")
}

func readHost(ctx context.Context, keyDir, endpoint, target string) (Result, error) {
	pem, err := os.ReadFile(keyDir + "/id")
	if err != nil {
		return Result{}, err
	}
	key, err := ssh.ParsePrivateKey(pem)
	if err != nil {
		return Result{}, err
	}
	buf, err := os.ReadFile(keyDir + "/host.pub")
	if err != nil {
		return Result{}, err
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(buf)
	if err != nil {
		return Result{}, err
	}
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c, ch, req, err := ssh.NewClientConn(conn, endpoint, &ssh.ClientConfig{User: "inventory", Auth: []ssh.AuthMethod{ssh.PublicKeys(key)}, HostKeyCallback: ssh.FixedHostKey(pub)})
	if err != nil {
		return Result{}, err
	}
	client := ssh.NewClient(c, ch, req)
	defer client.Close()
	pqc := sshPQC(keyDir, endpoint, c, pub)
	session, err := client.NewSession()
	if err != nil {
		return Result{}, err
	}
	defer session.Close()
	if target == "edge-01" {
		var output bytes.Buffer
		session.Stdout = &output
		if err := session.Run("hostname"); err != nil || strings.TrimSpace(output.String()) != target {
			return Result{}, unexpected
		}
		return result("The pinned SSH endpoint confirmed the Linux host edge-01.", true,
			sshFacts(keyDir, "hosts/edge-01", "users/edge-inventory", key.PublicKey())...).WithPQC(pqc), nil
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err = session.Start("binding"); err != nil {
		return Result{}, err
	}
	var identity struct{ Host, Role, Target, Database string }
	if err = json.NewDecoder(io.LimitReader(stdout, 2048)).Decode(&identity); err != nil {
		return Result{}, err
	}
	if err = session.Wait(); err != nil {
		return Result{}, err
	}
	if identity.Host != "app-01" || identity.Target != "db-01" || identity.Role != "report-reader" || identity.Database != "orders" {
		return Result{}, unexpected
	}
	facts := sshFacts(keyDir, "hosts/app-01", "users/app-inventory", key.PublicKey())
	facts = append(facts,
		fact("hosts/app-01", Services, "The Reports application answered the local metadata request.", "services/reports"),
		fact("hosts/app-01", Software, "Dartex Reports application is installed and responded.", "services/reports"),
		fact("hosts/app-01", Access, "Reports uses the report-reader role on orders. The PostgreSQL collector verifies the grant.", "users/report-reader"),
		fact("services/reports", Accounts, "Configured PostgreSQL role: report-reader.", "users/report-reader"),
		fact("services/reports", Access, "Database binding points to orders on db-01.", "datastores/orders"))
	return result("Reports on app-01 connected to orders on db-01 as report-reader.", true, facts...).WithPQC(pqc), nil
}

func sshPQC(keyDir, endpoint string, conn ssh.Conn, public ssh.PublicKey) PQCSurface {
	out := PQCSurface{ID: "transport", Protocol: "SSH", Location: endpoint,
		Observed: &PQCObservation{PeerKey: public.Type() + " " + ssh.FingerprintSHA256(public)}}
	if peer, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		chosen := peer.Algorithms()
		out.Observed.KeyExchange = chosen.KeyExchange
		out.Observed.Cipher = "read " + chosen.Read.Cipher + " / write " + chosen.Write.Cipher
		out.Observed.PeerKey = chosen.HostKey + " " + ssh.FingerprintSHA256(public)
	}
	file, err := os.Open(keyDir + "/pqc-sshd")
	if err != nil {
		return out
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(raw) > 8192 {
		return out
	}
	settings := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "ciphers", "kexalgorithms", "hostkeyalgorithms", "macs":
			settings[key] = value
		}
	}
	groups := algorithmList(settings["kexalgorithms"])
	out.Configured = &PQCConfiguration{Source: "Effective sshd configuration captured at fixture startup",
		Settings: settings, EnabledGroups: groups, GroupsComplete: len(groups) > 0, TransportRequired: true}
	return out
}

func algorithmList(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ':' || r == ' ' })
}

// Use a bounded account activity summary from the fixed SSH command. The
// inventory account is allowlisted. IPs, raw log lines and key bodies stay out
// of the wiki, and this source makes no claim about a complete SSH audit log.
func sshFacts(keyDir, host, identity string, accepted ssh.PublicKey) []Fact {
	facts := []Fact{
		fact(host, Auth, "SSH public-key authentication accepted for the pinned inventory connection."),
		fact(host, Users, "Local SSH inventory account accepted. Other local users and SSO groups are outside this check.", identity),
		fact(host, Trust, "Accepted inventory public-key fingerprint "+ssh.FingerprintSHA256(accepted)+". Other trusted keys were not enumerated.", identity),
		fact(identity, Auth, "A public key authenticated to the constrained inventory command.", host),
	}
	stamp, err := os.ReadFile(keyDir + "/activity/inventory.last")
	if err != nil {
		return facts
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(string(stamp)))
	if err != nil {
		return facts
	}
	now := time.Now().UTC()
	if !at.Before(now.AddDate(0, 0, -30)) && !at.After(now) {
		message := "inventory appeared in the SSH inventory command activity log. Coverage is limited to this account and command."
		facts = append(facts, fact(host, Logs, message, identity), fact(identity, Logs, message, host))
	}
	return facts
}

func postgres(ctx context.Context) (Result, error) {
	db, err := pgx.Connect(ctx, "postgres://dartex:inventory@db:5432/orders?sslmode=disable")
	if err != nil {
		return Result{}, err
	}
	defer db.Close(ctx)
	var allowed, other bool
	err = db.QueryRow(ctx, `SELECT has_table_privilege('report-reader','public.daily_totals','SELECT'),
 has_table_privilege('report-auditor','public.daily_totals','SELECT')`).Scan(&allowed, &other)
	if err != nil {
		return Result{}, err
	}
	if other {
		return Result{}, unexpected
	}
	var readerLogin, auditorLogin bool
	err = db.QueryRow(ctx, `SELECT
		(SELECT rolcanlogin FROM pg_roles WHERE rolname='report-reader'),
		(SELECT rolcanlogin FROM pg_roles WHERE rolname='report-auditor')`).Scan(&readerLogin, &auditorLogin)
	if err != nil {
		return Result{}, err
	}
	const orders = "datastores/orders"
	const reader = "users/report-reader"
	const auditor = "users/report-auditor"
	facts := []Fact{
		fact(orders, Auth, "The PostgreSQL inventory connection accepted password authentication. Other client authentication rules were not enumerated."),
		fact(orders, Users, fmt.Sprintf("report-reader exists. Login enabled: %t.", readerLogin), reader),
		fact(orders, Users, fmt.Sprintf("report-auditor exists. Login enabled: %t.", auditorLogin), auditor),
		fact(orders, Accounts, "Reports connects as the report-reader service identity.", reader),
		fact(reader, Auth, fmt.Sprintf("PostgreSQL role login enabled: %t.", readerLogin), orders),
		fact(auditor, Auth, fmt.Sprintf("PostgreSQL role login enabled: %t.", auditorLogin), orders),
		fact(auditor, Access, "No SELECT grant on daily_totals.", orders),
	}
	message := "report-reader has no SELECT grant on daily_totals. Report reads are denied."
	if allowed {
		message = "report-reader can read daily_totals. The control role report-auditor has no SELECT grant."
	}
	facts = append(facts, fact(orders, Access, message, reader), fact(reader, Access, message, orders))
	pqc := PQCSurface{ID: "transport", Protocol: "TLS", Location: "db:5432",
		Observed: &PQCObservation{Plaintext: true}}
	if rows, err := db.Query(ctx, `SELECT name, setting FROM pg_settings
		WHERE name IN ('ssl', 'ssl_ciphers', 'ssl_min_protocol_version', 'ssl_max_protocol_version',
		'ssl_groups', 'ssl_ecdh_curve', 'ssl_tls13_ciphers', 'ssl_cert_file', 'ssl_ca_file') ORDER BY name`); err == nil {
		settings, err := pgx.CollectRows(rows, pgSetting)
		if err == nil {
			values := settingsMap(settings)
			pqc.Configured = &PQCConfiguration{Source: "pg_settings", Settings: values,
				PlaintextOnly: values["ssl"] == "off", EnabledGroups: algorithmList(values["ssl_groups"])}
		}
	}
	return result(message, allowed, facts...).WithPQC(pqc), nil
}

type stringPair struct{ name, value string }

func pgSetting(row pgx.CollectableRow) (value stringPair, err error) {
	err = row.Scan(&value.name, &value.value)
	return
}

func settingsMap(values []stringPair) map[string]string {
	settings := make(map[string]string, len(values))
	for _, pair := range values {
		settings[pair.name] = pair.value
	}
	return settings
}
func proxy(host, name string) func(context.Context) (Result, error) {
	return func(ctx context.Context) (Result, error) {
		req, err := http.NewRequestWithContext(ctx, "HEAD", "http://"+host+"/", nil)
		if err != nil {
			return Result{}, err
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return Result{}, err
		}
		defer res.Body.Close()
		if host == "preview" {
			if res.StatusCode != http.StatusOK || res.Header.Get("X-Dartex-Site") != "preview" {
				return Result{}, unexpected
			}
			message := "NGINX on edge-01 served the static Dartex website with HTTP 200."
			return result(message, true, fact("services/website", Services, message)).WithPQC(HTTPPQC(req.URL.String(), res.TLS)), nil
		}
		if res.Header.Get("X-Lab-Proxy") != name || (res.StatusCode != 200 && res.StatusCode != 403) {
			return Result{}, unexpected
		}
		message := fmt.Sprintf("%s reached Reports on app-01. The app returned HTTP %d.", name, res.StatusCode)
		return result(message, true, fact("services/"+host, Services, message, "services/reports")).WithPQC(HTTPPQC(req.URL.String(), res.TLS)), nil
	}
}
func inventory(ctx context.Context) (Result, error) {
	client, err := inventoryClient()
	if err != nil {
		return Result{}, err
	}
	ctx, tlsState := TraceTLS(ctx)
	list, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return Result{}, err
	}
	message := fmt.Sprintf("Read-only inventory · %d buckets returned by AWS Emulator.", len(list.Buckets))
	return result(message, true, fact("network/aws", Inventory, message)).WithPQC(HTTPPQC("https://aws:9297", tlsState())), nil
}

func get(ctx context.Context, client *http.Client, url, auth string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return unexpected
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}
func kube(ctx context.Context) (Result, error) {
	ctx, tlsState := TraceTLS(ctx)
	client, err := Client("/kube/ca", "kube")
	if err != nil {
		return Result{}, err
	}
	client.CheckRedirect = httpClient.CheckRedirect
	key, err := os.ReadFile("/kube/token")
	if err != nil {
		return Result{}, err
	}
	auth := "Bearer " + strings.TrimSpace(string(key))
	var deployment struct {
		Spec struct {
			Template struct {
				Spec struct{ ServiceAccountName string }
			}
		}
	}
	var service struct {
		Spec struct{ Selector map[string]string }
	}
	if err = get(ctx, client, "https://kube:6443/apis/apps/v1/namespaces/default/deployments/reports", auth, &deployment); err != nil {
		return Result{}, err
	}
	if err = get(ctx, client, "https://kube:6443/api/v1/namespaces/default/services/reports", auth, &service); err != nil {
		return Result{}, err
	}
	if service.Spec.Selector["app"] != "reports" || deployment.Spec.Template.Spec.ServiceAccountName != "reports" {
		return Result{}, unexpected
	}
	const cluster = "clusters/reporting-kubernetes"
	const workload = "services/reporting-workload"
	const account = "users/reports-k8s"
	message := "Deployment reports declares the reports service account. Service reports selects app=reports. Runtime status is unknown."
	facts := []Fact{
		fact(cluster, Auth, "The Kubernetes API accepted the lab inventory bearer token over TLS."),
		fact(cluster, Accounts, "reports service account is configured on the Reports deployment.", account),
		fact(cluster, Services, message, workload),
		fact(workload, Accounts, "Deployment template names the reports service account.", account),
		fact(account, Services, "Referenced in the Reports deployment template. Runtime use is unverified.", workload),
	}
	var jobList struct {
		Items []struct {
			Metadata struct{ Name string }
			Spec     struct {
				Schedule    string
				Suspend     bool
				JobTemplate struct {
					Spec struct {
						Template struct {
							Spec struct{ ServiceAccountName string }
						}
					}
				}
			}
		}
	}
	// Older fixtures may not have the CronJob inventory permission.
	if err := get(ctx, client, "https://kube:6443/apis/batch/v1/namespaces/default/cronjobs", auth, &jobList); err == nil {
		found := false
		for _, job := range jobList.Items {
			if job.Metadata.Name != "reports-refresh" || job.Spec.JobTemplate.Spec.Template.Spec.ServiceAccountName != "reports" {
				continue
			}
			found = true
			jobFact := fmt.Sprintf("reports-refresh is scheduled as %s and runs as reports. Suspended: %t.", job.Spec.Schedule, job.Spec.Suspend)
			for _, asset := range []string{cluster, workload, account} {
				facts = append(facts, fact(asset, Jobs, jobFact, account))
			}
		}
		if !found {
			facts = append(facts, fact(cluster, Jobs, "The Kubernetes API returned no matching reports-refresh CronJob with the expected run-as identity."))
		}
	}
	return result(message, true, facts...).WithPQC(HTTPPQC("https://kube:6443", tlsState())), nil
}
func okta(ctx context.Context) (Result, error) {
	var members, users []struct{ ID string }
	for path, out := range map[string]any{"groups/00gdartex/users": &members, "apps/0oadartex/users": &users} {
		if err := get(ctx, httpClient, "http://okta:8080/api/v1/"+path, "SSWS fixture-reader", out); err != nil {
			return Result{}, err
		}
	}
	member, assigned := false, false
	for _, m := range members {
		if m.ID == "00udartex" {
			member = true
		}
	}
	for _, u := range users {
		if u.ID == "00udartex" {
			assigned = true
		}
	}
	const alex = "users/alex"
	const directory = "network/okta"
	group := "Alex is not a member of the Reporting group within the checked directory scope."
	if member {
		group = "Alex belongs to the Reporting group in the Okta emulator."
	}
	assignment := "Alex has no direct assignment to Reports."
	if assigned {
		assignment = "Alex has a direct Reports assignment. An assignment does not establish an active session."
	}
	return result(group+" "+assignment, assigned,
		fact("overview", Users, group, alex),
		fact(directory, Users, group, alex),
		fact(alex, Users, group, directory),
		fact(alex, Access, assignment, "services/reports")).WithPQC(HTTPPQC("http://okta:8080", nil)), nil
}
func rpc(ctx context.Context, id int, method string, params any) (json.RawMessage, error) {
	msg := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		msg["id"] = id
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://cloudflare:8080/mcp", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if id == 0 && res.StatusCode == 202 {
		return nil, nil
	}
	var response struct {
		ID     int
		Result json.RawMessage
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&response) != nil || response.ID != id || response.Result == nil {
		return nil, unexpected
	}
	return response.Result, nil
}
func cloudflare(ctx context.Context) (Result, error) {
	_, err := rpc(ctx, 1, "initialize", map[string]any{"protocolVersion": "2025-03-26", "clientInfo": map[string]string{"name": "dartex", "version": "beta"}, "capabilities": struct{}{}})
	if err != nil {
		return Result{}, err
	}
	if _, err = rpc(ctx, 0, "notifications/initialized", struct{}{}); err != nil {
		return Result{}, err
	}
	data, err := rpc(ctx, 2, "tools/call", map[string]any{"name": "list_dns_records", "arguments": map[string]string{"zone_id": "lab"}})
	if err != nil {
		return Result{}, err
	}
	var answer struct {
		Content []struct{ Type, Text string }
		IsError bool
	}
	var records []struct{ Name, Type, Content string }
	if json.Unmarshal(data, &answer) != nil || answer.IsError || len(answer.Content) != 1 || answer.Content[0].Type != "text" || json.Unmarshal([]byte(answer.Content[0].Text), &records) != nil {
		return Result{}, unexpected
	}
	for _, r := range records {
		if r.Name == "reports.example.test" && r.Type == "CNAME" && r.Content == "nginx" {
			message := "reports.example.test points to nginx in the synthetic DNS zone."
			return result(message, true, fact("network/dns", Inventory, message, "services/nginx")).
				WithPQC(HTTPPQC("http://cloudflare:8080/mcp", nil)), nil
		}
	}
	message := "No matching route in the synthetic zone."
	return result(message, false, fact("network/dns", Inventory, message)).WithPQC(HTTPPQC("http://cloudflare:8080/mcp", nil)), nil
}
