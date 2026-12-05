package annotate_region

import (
	"context"
	"io"
)

type Config struct {
	DryRun  bool
	Verbose bool
	Context context.Context
	Output  io.Writer
}
