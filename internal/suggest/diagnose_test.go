package suggest_test

import (
	"context"
	"testing"

	"github.com/speakeasy-api/speakeasy/internal/suggest"
	"github.com/stretchr/testify/require"
)

// TestDiagnose verifies the top-level Diagnose function returns diagnostics.
// This exercises schemas.LoadDocument, openapi.GetOASSummary, and
// suggestions.Diagnose, which back `speakeasy lint --suggestions` and the
// diagnosis step in `speakeasy run`.
func TestDiagnose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		schemaPath        string
		expectedDiagTypes int // number of distinct diagnostic types returned
	}{
		{"Simple spec", "testdata/simple.yaml", 1},
		{"Petstore spec", "testdata/petstore.yaml", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			diagnosis, err := suggest.Diagnose(context.Background(), tt.schemaPath)
			require.NoError(t, err)
			require.NotNil(t, diagnosis)
			require.Len(t, diagnosis, tt.expectedDiagTypes)
		})
	}
}
