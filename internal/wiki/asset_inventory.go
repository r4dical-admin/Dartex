package wiki

import (
	"fmt"
	"strings"

	"dartex/internal/lab"
)

// AddAssetInventory renders source-attributed container and account pages.
// Service links can only resolve to an observed page in this environment.
func (s Snapshot) AddAssetInventory(source Source, inventory lab.InventorySnapshot, servicePages map[string]string) {
	for _, host := range inventory.Hosts {
		id := "hosts/" + source.ID + "-" + strings.ToLower(host.Name)
		p := page(id, host.Name, "Container host listed in the uploaded runtime inventory.", "overview",
			option("Review the container before isolating or restarting it.", "Availability depends on the service hosted by this container.", "Confirm its runtime state and test its linked service after a change."))
		p.Facts = []Evidence{
			{lab.Fact{Asset: id, Field: lab.Inventory, Text: fmt.Sprintf("Container state · %s", host.Status)}, source.ID},
			{lab.Fact{Asset: id, Field: lab.Software, Text: "Container image · " + host.Image}, source.ID},
		}
		s.Pages[id] = p
		if target := servicePages[host.Service]; s.Pages[target].ID != "" {
			relate(s.Pages, id, target, "Hosts", "Runs on")
		}
	}
	for _, user := range inventory.Users {
		id := "users/" + source.ID + "-" + strings.ToLower(user.ID)
		p := page(id, user.Name, "Application account listed in the uploaded user roster.", "overview",
			option("Review the account’s role and disable it through the application if needed.", "The account can lose access to the application and its resources.", "Confirm the change in the application’s account settings."))
		status := "Enabled"
		if user.Disabled {
			status = "Disabled"
		}
		p.Facts = []Evidence{
			{lab.Fact{Asset: id, Field: lab.Users, Text: "Application role · " + user.Role}, source.ID},
			{lab.Fact{Asset: id, Field: lab.Inventory, Text: "Application account status · " + status}, source.ID},
		}
		s.Pages[id] = p
		if target := servicePages[inventory.UserService]; s.Pages[target].ID != "" {
			relate(s.Pages, id, target, "Account in", "Configured account")
		}
	}
}
