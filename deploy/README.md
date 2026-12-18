# deploy/

Deployment configuration. Helm charts are shared by every environment; differences live only in values files (`values-compose`, `values-kind`, `values-staging`, `values-prod`). Infrastructure code (Terraform, Talos) lands here when the hosted cluster is built.
