package main

type port struct {
	number  int
	profile string
	service string
}

// ports lists every host port the local stack uses. It is the port plan: a
// task that adds a service takes its port from here, or changes it here.
var ports = []port{
	{5432, "core", "Postgres"},
	{7233, "core", "Temporal"},
	{8233, "core", "Temporal UI"},
	{3000, "core", "Forgejo staging (HTTP)"},
	{2222, "core", "Forgejo staging (SSH)"},
	{3001, "core", "Forgejo github-standin (HTTP)"},
	{2223, "core", "Forgejo github-standin (SSH)"},
	{9000, "core", "MinIO (S3 API)"},
	{9001, "core", "MinIO console"},
	{8080, "core", "api"},
	{8081, "core", "model-gateway"},
	{8082, "core", "agentgateway"},
	{8083, "core", "integrations"},
	{5173, "core", "web"},

	{4317, "obs", "OTel Collector (gRPC)"},
	{4318, "obs", "OTel Collector (HTTP)"},
	{9090, "obs", "Prometheus"},
	{3100, "obs", "Loki"},
	{3002, "obs", "Grafana"},

	{5556, "auth", "Dex"},
	{8087, "auth", "api of TestLogin"},

	{5557, "github-login-test", "Dex with GitHub"},
	{8086, "github-login-test", "api"},

	{8084, "sample", "sample service"},

	{5001, "kind", "local image registry"},
	{5002, "kind", "registry of environment snapshots"},
	{8088, "kind", "ingress (HTTP)"},
	{8443, "kind", "ingress (HTTPS)"},
	{8085, "kind", "sample service, through Tilt"},
	{10350, "kind", "Tilt UI"},
}
