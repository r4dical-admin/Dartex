package lab

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type MariaDBConfig struct {
	Address, Schema, Username, Password string
	PrivateNetwork, MetadataView        bool
}

// MariaDB reads server and schema metadata. The collector neither requests
// application rows nor needs a credential with write privileges.
func MariaDB(ctx context.Context, asset string, config MariaDBConfig) (Result, error) {
	settings := mysql.NewConfig()
	settings.Net, settings.Addr = "tcp", config.Address
	settings.User, settings.Passwd = config.Username, config.Password
	settings.Timeout, settings.ReadTimeout, settings.WriteTimeout = 4*time.Second, 4*time.Second, 4*time.Second
	var tlsObservation *PQCObservation
	if !config.PrivateNetwork {
		host, _, err := net.SplitHostPort(config.Address)
		if err != nil {
			return Result{}, err
		}
		settings.TLS = &tls.Config{ServerName: host, VerifyConnection: func(state tls.ConnectionState) error {
			tlsObservation = TLSObservation(state)
			return nil
		}}
	}
	connector, err := mysql.NewConnector(settings)
	if err != nil {
		return Result{}, fmt.Errorf("MariaDB connection configuration: %w", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Result{}, fmt.Errorf("MariaDB read-only session: %w", err)
	}
	defer tx.Rollback()

	var version, principal string
	var requireTLS bool
	err = tx.QueryRowContext(ctx, "SELECT VERSION(), CURRENT_USER(), @@GLOBAL.require_secure_transport").Scan(&version, &principal, &requireTLS)
	if err != nil {
		return Result{}, fmt.Errorf("MariaDB server metadata: %w", err)
	}
	if !strings.Contains(strings.ToLower(version), "mariadb") {
		return Result{}, errors.New("The configured server did not identify itself as MariaDB.")
	}

	inventory, err := mariaDBInventory(ctx, tx, asset, config, version, principal, requireTLS)
	if err != nil {
		return inventory, err
	}
	return inventory.WithPQC(mariaDBPQC(ctx, tx, config, requireTLS, tlsObservation)), nil
}

func mariaDBPQC(ctx context.Context, tx *sql.Tx, config MariaDBConfig, requireTLS bool, observation *PQCObservation) PQCSurface {
	values := mariaDBSettings(ctx, tx, `SHOW GLOBAL VARIABLES WHERE Variable_name IN
		('have_ssl','ssl_cipher','ssl_cert','ssl_ca','tls_version','version_ssl_library')`)
	session := mariaDBSettings(ctx, tx, `SHOW SESSION STATUS WHERE Variable_name IN ('Ssl_cipher','Ssl_version')`)
	if observation == nil {
		observation = &PQCObservation{Version: session["ssl_version"], Cipher: session["ssl_cipher"], Plaintext: config.PrivateNetwork}
	}
	return PQCSurface{ID: "transport", Protocol: "TLS", Location: config.Address,
		Configured: &PQCConfiguration{Source: "MariaDB server variables", Settings: values,
			TransportRequired: requireTLS, PlaintextOnly: values["have_ssl"] == "DISABLED" || values["have_ssl"] == "NO"},
		Observed: observation}
}

func mariaDBSettings(ctx context.Context, tx *sql.Tx, query string) map[string]string {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if rows.Scan(&key, &value) != nil {
			return nil
		}
		values[strings.ToLower(key)] = value
	}
	if rows.Err() != nil {
		return nil
	}
	return values
}

func mariaDBInventory(ctx context.Context, tx *sql.Tx, asset string, config MariaDBConfig, version, principal string, requireTLS bool) (Result, error) {
	transport := "Verified TLS for the collector connection"
	if config.PrivateNetwork {
		transport = "Collector uses the configured private network without TLS"
	}
	tlsPolicy := "Server allows connections without TLS"
	if requireTLS {
		tlsPolicy = "Server requires secure transport"
	}
	out := Result{Summary: "MariaDB metadata collected", Proof: true, Facts: []Fact{
		fact(asset, Software, "MariaDB version · "+version),
		fact(asset, Accounts, "Inventory login · "+principal),
		fact(asset, Auth, transport),
		fact(asset, Auth, tlsPolicy),
		fact(asset, Inventory, "Configured schema · "+config.Schema),
	}}

	var tables, views int
	if config.MetadataView {
		err := tx.QueryRowContext(ctx, `SELECT table_count, view_count
   FROM dartex_inventory.schema_counts WHERE schema_name = ?`, config.Schema).Scan(&tables, &views)
		if err != nil {
			return Result{}, fmt.Errorf("MariaDB schema counts view: %w", err)
		}
		out.Summary = fmt.Sprintf("MariaDB metadata collected · base tables %d · views %d", tables, views)
		out.Facts = append(out.Facts, fact(asset, Inventory, fmt.Sprintf("Metadata view reports base tables %d and views %d.", tables, views)))
		return out, nil
	}

	var visible bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?)`, config.Schema).Scan(&visible)
	if err != nil {
		return Result{}, fmt.Errorf("MariaDB schema visibility: %w", err)
	}
	if !visible {
		out.Facts = append(out.Facts, fact(asset, Inventory, "Schema metadata is unavailable to this login."))
		return out, nil
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(CASE WHEN TABLE_TYPE = 'BASE TABLE' THEN 1 END),
  COUNT(CASE WHEN TABLE_TYPE = 'VIEW' THEN 1 END)
  FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?`, config.Schema).Scan(&tables, &views)
	if err != nil {
		return Result{}, fmt.Errorf("MariaDB visible objects: %w", err)
	}
	out.Summary = fmt.Sprintf("MariaDB metadata collected · visible base tables %d · visible views %d", tables, views)
	out.Facts = append(out.Facts, fact(asset, Inventory, fmt.Sprintf("Objects visible to this login · base tables %d · views %d.", tables, views)))
	return out, nil
}
