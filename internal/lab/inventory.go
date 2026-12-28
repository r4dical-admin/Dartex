package lab

// InventorySnapshot describes the verified contents returned by a source.
// An empty list is a full snapshot with no entries.
type InventorySnapshot struct {
	Hosts       []InventoryHost
	Users       []InventoryUser
	UserService string
}

type InventoryHost struct {
	Name, Image, Status, Service string
}

type InventoryUser struct {
	ID, Name, Role string
	Disabled       bool
}
