// The reporting app runs on the disposable Linux target, outside Dartex.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

var page = template.Must(template.New("sample").Parse(`<!doctype html><meta name="viewport" content="width=device-width"><title>Reports · Dartex lab</title>
<style>body{font:18px/1.6 system-ui;background:#f1f5f4;color:#122421;margin:10vh auto;max-width:640px;padding:20px}main{background:white;padding:36px;border:1px solid #c2cbc9;border-radius:16px}h1{font-size:2.3em;letter-spacing:-.05em}small{color:#386e60}strong{font:600 2em monospace}a{color:#00685c}</style>
<main><small>DARTEX LAB &nbsp; / &nbsp; {{.Via}}</small><h1>Daily order report</h1>
{{if .OK}}<strong>{{.Count}} orders</strong><p>Read from orders-pg as report-reader.</p><p>{{.Archive}}</p>{{else}}<p>Report unavailable. The reporting job could not read the order totals.</p>{{end}}
<a href="/">Refresh report</a></main><p>Disposable sample data · Beta software · Use at your own risk.</p>`))

func saveReport(n int) string {
	const failed = "Local report storage unavailable"
	file, err := os.CreateTemp("/reports", ".daily-*")
	if err != nil {
		return failed
	}
	defer os.Remove(file.Name())
	_, writeErr := fmt.Fprintf(file, "%d orders\n", n)
	if err := file.Close(); err != nil || writeErr != nil {
		return failed
	}
	if err := os.Rename(file.Name(), "/reports/daily.txt"); err != nil {
		return failed
	}
	return "Saved locally · /reports/daily.txt"
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		db, err := pgx.Connect(ctx, "postgres://report-reader:fixture@db:5432/orders?sslmode=disable")
		if err != nil {
			http.Error(w, "Database unavailable", 503)
			return
		}
		defer db.Close(ctx)
		switch r.URL.Path {
		case "/binding":
			var role, dbName string
			if db.QueryRow(ctx, "select current_user, current_database()").Scan(&role, &dbName) != nil {
				http.Error(w, "binding unavailable", 503)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"role": role, "database": dbName, "host": "app-01", "target": "db-01"})
		case "/":
			var total int
			err = db.QueryRow(ctx, "select sum(orders) from public.daily_totals").Scan(&total)
			via := r.Header.Get("X-Lab-Proxy")
			w.Header().Set("X-Lab-Proxy", via)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			status := ""
			if err != nil {
				w.WriteHeader(403)
			} else if r.Method == "GET" {
				status = saveReport(total)
			}
			page.Execute(w, map[string]any{"Via": via, "OK": err == nil, "Count": total, "Archive": status})
		default:
			http.NotFound(w, r)
		}
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}
