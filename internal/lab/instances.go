package lab

import "context"

// The lab registry binds each stable instance ID to one fixed reader. A host
// is identified by (Environment, Target). Provider targets are not hosts.
type Environment struct {
	ID, Name, Description string
}

type Instance struct {
	ID, PluginID, Environment, Target, Source string
	Host                                      bool
	Read                                      func(context.Context) (Result, error)
}

var Plugins = map[string]string{
	"linux": "Linux / SSH", "postgresql": "PostgreSQL", "nginx": "NGINX", "apache": "Apache",
	"aws": "AWS", "kubernetes": "Kubernetes", "cloudflare": "Cloudflare", "okta": "Okta",
}

func Registry(preview bool) ([]Environment, []Instance) {
	environments := []Environment{{"lab", "Reporting lab", "Order reports, web routes and shared services"}}
	// Keep the first eight instance IDs compatible with existing PocketBase rows.
	instances := []Instance{
		{"linux", "linux", "lab", "app-01", "Pinned SSH · report identity", true, host},
		{"linux-edge", "linux", "lab", "edge-01", "Pinned SSH · proxy hostname", true, edge},
		{"postgresql", "postgresql", "lab", "db-01", "PostgreSQL · orders catalog", true, postgres},
		{"nginx", "nginx", "lab", "edge-01", "HTTP · reporting proxy", true, proxy("nginx", "NGINX")},
		{"apache", "apache", "lab", "edge-02", "HTTP · reporting proxy", true, proxy("apache", "Apache")},
		{"aws", "aws", "lab", "AWS Emulator", "Read-only S3 inventory", false, inventory},
		{"kubernetes", "kubernetes", "lab", "Local cluster", "Kubernetes API · default namespace", false, kube},
		{"cloudflare", "cloudflare", "lab", "example.test", "MCP · local DNS fixture", false, cloudflare},
		{"okta", "okta", "lab", "Okta emulator", "Reporting group and app assignments", false, okta},
	}
	if preview {
		environments = append(environments, Environment{"preview", "Website preview", "Static website served by an independent NGINX container"})
		instances = append(instances, Instance{"preview-nginx", "nginx", "preview", "edge-01", "HTTP · static website", true, proxy("preview", "NGINX")})
	}
	return environments, instances
}
