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
	Proof bool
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
		return Result{"The pinned SSH endpoint confirmed the Linux host edge-01.", true}, nil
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
	return Result{"Reports on app-01 connected to orders on db-01 as report-reader.", true}, nil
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
	if !allowed {
		return Result{"report-reader has no SELECT grant on daily_totals. Report reads are denied.", false}, nil
	}
	return Result{"report-reader can read daily_totals. The control role report-auditor has no SELECT grant.", true}, nil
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
			return Result{"NGINX on edge-01 served the static Dartex website with HTTP 200.", true}, nil
		}
		if res.Header.Get("X-Lab-Proxy") != name || (res.StatusCode != 200 && res.StatusCode != 403) {
			return Result{}, unexpected
		}
		return Result{fmt.Sprintf("%s reached Reports on app-01. The app returned HTTP %d.", name, res.StatusCode), true}, nil
	}
}
func inventory(ctx context.Context) (Result, error) {
	client, err := inventoryClient()
	if err != nil {
		return Result{}, err
	}
	list, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return Result{}, err
	}
	return Result{fmt.Sprintf("Read-only inventory · %d buckets returned by AWS Emulator.", len(list.Buckets)), true}, nil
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
	return Result{"Deployment reports declares the reports service account. Service reports selects app=reports. Runtime status is unknown.", true}, nil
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
	if !assigned {
		return Result{"Alex has no direct assignment to Reports.", false}, nil
	}
	if !member {
		return Result{"Alex has a direct Reports assignment outside the Reporting group.", true}, nil
	}
	return Result{"Alex belongs to Reporting and has a direct Reports assignment. Session activity is unknown.", true}, nil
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
			return Result{"reports.example.test points to nginx in the synthetic DNS zone.", true}, nil
		}
	}
	return Result{"No matching route in the synthetic zone.", false}, nil
}
