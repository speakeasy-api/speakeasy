package prompts

import (
	"testing"

	"github.com/speakeasy-api/huh"
	"github.com/speakeasy-api/speakeasy/internal/charm/styles"
	"github.com/stretchr/testify/require"
)

func TestRustAlphaSDKOption(t *testing.T) {
	t.Parallel()

	rust := huh.NewOption("Rust "+styles.DimmedItalic.Render("alpha"), "rust")
	require.Contains(t, getSDKTargetOptions(), rust)
	require.NoError(t, checkTargetAccess(t.Context(), rust.Value))
}
