package lab

// Field is a typed slice of an asset's local configuration or observed use.
type Field string

const (
	Auth      Field = "auth"
	Users     Field = "users"
	Logs      Field = "logs"
	Accounts  Field = "accounts"
	Trust     Field = "trust"
	Jobs      Field = "jobs"
	Services  Field = "services"
	Software  Field = "software"
	Access    Field = "access"
	Inventory Field = "inventory"
)

// Fact is normalized to a named asset and field. It carries no credential
// material or raw log lines. A link points to another asset in the same scope.
type Fact struct {
	Asset, Text, Link string
	Field             Field
}

func fact(asset string, field Field, message string, link ...string) Fact {
	out := Fact{Asset: asset, Field: field, Text: message}
	if len(link) > 0 {
		out.Link = link[0]
	}
	return out
}
