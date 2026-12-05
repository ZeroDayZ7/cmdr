package info_go

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runTree(cmd *cobra.Command) error {
	_, err := fmt.Fprintln(cmd.OutOrStdout(), `
.
├── cmd/              # Entry points for the app (main.go for each service)
│   ├── api/          # HTTP API service
│   │   └── main.go
│   └── worker/       # Background worker service
│       └── main.go
├── internal/         # Private application code (business logic)
│   ├── service/      # Service layer
│   ├── repository/   # Data access
│   └── config/       # App configuration files
├── pkg/              # Public reusable libraries
├── api/              # API definitions (OpenAPI/Swagger, gRPC proto)
├── configs/          # YAML, JSON, TOML configuration
├── deployments/      # Kubernetes, Docker, and deployment files
├── scripts/          # Build and migration scripts
├── test/             # Test suites
├── migrations/       # Database migrations
├── web/              # Frontend assets
├── build/            # Build outputs
├── docs/             # Documentation
├── tools/            # Developer utilities
├── assets/           # Static assets
└── vendor/           # Vendored dependencies
	`)
	return err
}
