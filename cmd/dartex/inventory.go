package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"dartex/internal/lab"
)

const inventoryPlugin = "asset-inventory"
const maxInventoryReport = 96 << 10

var imageReference = regexp.MustCompile("^[A-Za-z0-9_./:@-]+$")

func inventoryResult(snapshot *lab.InventorySnapshot) (lab.Result, error) {
	if snapshot == nil || snapshot.Hosts == nil || snapshot.Users == nil || len(snapshot.Hosts) > 128 || len(snapshot.Users) > 256 {
		return lab.Result{}, errors.New("Provide complete Hosts and Users lists, with at most 128 hosts and 256 users.")
	}
	if !validProbe(snapshot.UserService) {
		return lab.Result{}, errors.New("Use an approved service target ID for the user roster.")
	}
	hosts := map[string]bool{}
	for _, host := range snapshot.Hosts {
		key := strings.ToLower(host.Name)
		if !targetPattern.MatchString(host.Name) || hosts[key] || len(host.Image) > 255 || !imageReference.MatchString(host.Image) ||
			!slices.Contains([]string{"running", "paused", "stopped"}, host.Status) || !validProbe(host.Service) {
			return lab.Result{}, errors.New("Check host names, container images, status and service target IDs. Host names must be unique.")
		}
		hosts[key] = true
	}
	users := map[string]bool{}
	for _, user := range snapshot.Users {
		key := strings.ToLower(user.ID)
		if !targetPattern.MatchString(user.ID) || users[key] || strings.TrimSpace(user.Name) == "" || !validEnvironmentText(user.Name, 128) ||
			!slices.Contains([]string{"admin", "user"}, user.Role) {
			return lab.Result{}, errors.New("Check account IDs, display names, and roles. Account IDs must be unique.")
		}
		users[key] = true
	}

	// Normalize entry order so repeated snapshots can be compared by content.
	slices.SortFunc(snapshot.Hosts, func(a, b lab.InventoryHost) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	slices.SortFunc(snapshot.Users, func(a, b lab.InventoryUser) int { return strings.Compare(strings.ToLower(a.ID), strings.ToLower(b.ID)) })
	return lab.Result{
		Summary:   fmt.Sprintf("%d container hosts and %d application accounts in the uploaded inventory", len(snapshot.Hosts), len(snapshot.Users)),
		Proof:     true,
		Inventory: snapshot,
	}, nil
}

func validProbe(id string) bool {
	return id == "" || (len(id) <= 48 && environmentID.MatchString(id))
}
