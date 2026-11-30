package ci

import (
	"context"
	"fmt"

	"github.com/speakeasy-api/speakeasy/internal/model"
)

// removedCommand returns a hidden command that fails with a clear error for a
// CI subcommand that no longer exists. Without it, the ci command group prints
// its help and exits successfully, which would make an outdated CI step that
// still invokes the subcommand appear to pass.
func removedCommand(usage, reason string) model.Command {
	return &model.ExecutableCommand[struct{}]{
		Usage:  usage,
		Short:  "Removed: " + reason,
		Hidden: true,
		Run: func(_ context.Context, _ struct{}) error {
			return fmt.Errorf("speakeasy ci %s has been removed: %s", usage, reason)
		},
	}
}

var (
	removedSuggestCmd  = removedCommand("suggest", "OpenAPI suggestions are no longer supported")
	removedFinalizeCmd = removedCommand("finalize", "OpenAPI suggestion pull requests are no longer supported")
)
