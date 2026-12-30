package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"

	"dartex/internal/lab"
)

const mariaDBPlugin = "mariadb"

type mariaDBTarget struct {
	ID, Name, Address, Schema, Username, PasswordEnv string
	PrivateNetwork, MetadataView                     bool
}

var mariaDBPasswordEnv = regexp.MustCompile("^DARTEX_MARIADB_[A-Z0-9_]{1,64}$")

func loadMariaDBTargets(raw string) (map[string]mariaDBTarget, error) {
	targets := map[string]mariaDBTarget{}
	if raw == "" {
		return targets, nil
	}
	var input []mariaDBTarget
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		return nil, errors.New("DARTEX_MARIADB_TARGETS must contain a JSON array of approved targets.")
	}
	for _, target := range input {
		_, duplicate := targets[target.ID]
		if duplicate || !validProbe(target.ID) || target.ID == "" || !targetPattern.MatchString(target.Name) {
			return nil, errors.New("Each MariaDB target needs a unique ID and a short name.")
		}
		host, port, err := net.SplitHostPort(target.Address)
		n, perr := strconv.Atoi(port)
		if err != nil || host == "" || perr != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("MariaDB target %s requires one host and one TCP port.", target.ID)
		}
		if !targetPattern.MatchString(target.Username) || target.Schema == "" || strings.TrimSpace(target.Schema) != target.Schema ||
			!validEnvironmentText(target.Schema, 64) || !mariaDBPasswordEnv.MatchString(target.PasswordEnv) {
			return nil, fmt.Errorf("MariaDB target %s requires a schema, collector username and DARTEX_MARIADB_ password reference.", target.ID)
		}
		targets[target.ID] = target
	}
	return targets, nil
}

func (target mariaDBTarget) read(ctx context.Context, asset string) (lab.Result, error) {
	if target.ID == "" {
		return lab.Result{}, errors.New("MariaDB target is no longer configured")
	}
	password := os.Getenv(target.PasswordEnv)
	if password == "" {
		return lab.Result{}, errors.New("MariaDB collector password is unavailable")
	}
	return lab.MariaDB(ctx, asset, lab.MariaDBConfig{
		Address: target.Address, Schema: target.Schema, Username: target.Username, Password: password,
		PrivateNetwork: target.PrivateNetwork, MetadataView: target.MetadataView,
	})
}
