# deploy/

Deployment configuration. The Helm charts in [helm/](helm/README.md) are shared by kind, staging and prod; differences live only in values files. Compose does not use Helm. `package-mirror/` configures the package mirror for sandboxes, also in compose. `Dockerfile` builds the image of tada's own services. Infrastructure code (Terraform, Talos) lands here when the hosted cluster is built.
