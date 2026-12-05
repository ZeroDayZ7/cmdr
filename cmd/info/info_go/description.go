package info_go

import (
	"fmt"

	"github.com/spf13/cobra"
)

func runDescription(cmd *cobra.Command) error {
	_, err := fmt.Fprintln(cmd.OutOrStdout(), `
Go is commonly used for:
1. API and microservices
2. Network services (HTTP, TCP, gRPC)
3. CLI tools
4. Queue workers
5. Distributed systems (Kubernetes, Etcd)
6. Monitoring tools (Prometheus exporters)
7. Rapid backend prototyping
...and more.
	`)
	return err
}
