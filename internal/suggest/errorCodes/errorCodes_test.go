package errorCodes_test

import (
	"context"
	"os"
	"testing"

	"github.com/speakeasy-api/speakeasy-core/suggestions"
	"github.com/speakeasy-api/speakeasy/internal/schemas"
	"github.com/speakeasy-api/speakeasy/internal/suggest/errorCodes"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestBuildErrorCodesOverlay(t *testing.T) {
	t.Parallel()

	type args struct {
		name, in, out string
	}
	toTest := []args{
		{"Simple petstore", "testData/petstore.yaml", "testData/petstore_expected.yaml"},
		{"Reuse 4XX code", "testData/reuse4xx.yaml", "testData/reuse4xx_expected.yaml"},
		{"Simple case -- add all missing", "testData/simple.yaml", "testData/simple_expected.yaml"},
		{"Name conflict in added schema", "testData/nameConflict.yaml", "testData/nameConflict_expected.yaml"},
	}

	for _, tt := range toTest {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()

			overlay, err := errorCodes.BuildErrorCodesOverlay(ctx, tt.in)
			require.NoError(t, err)

			schemaBytes, err := os.ReadFile(tt.in)
			require.NoError(t, err)

			var root yaml.Node
			require.NoError(t, yaml.Unmarshal(schemaBytes, &root))
			err = overlay.ApplyTo(&root)
			require.NoError(t, err)

			// Read the expected YAML file
			expectedBytes, err := os.ReadFile(tt.out)
			require.NoError(t, err)

			// Convert root to YAML
			actualBytes, err := yaml.Marshal(&root)
			require.NoError(t, err)

			// Compare the actual and expected YAML
			require.YAMLEq(t, string(expectedBytes), string(actualBytes))
		})
	}
}

func TestDiagnose(t *testing.T) {
	t.Parallel()

	type args struct {
		name, schema  string
		expectedCount int
	}
	toTest := []args{
		{"Most errors missing", "testData/simple.yaml", 3},
		{"Already defined error codes", "testData/simple_expected.yaml", 0},
	}

	for _, tt := range toTest {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			_, doc, err := schemas.LoadDocument(ctx, tt.schema)
			require.NoError(t, err)

			diagnosis := errorCodes.Diagnose(doc)
			if tt.expectedCount == 0 {
				require.Empty(t, diagnosis)
				return
			}
			require.Len(t, diagnosis, 1)

			diagnostics, ok := diagnosis[suggestions.MissingErrorCodes]
			require.True(t, ok)

			require.Len(t, diagnostics, tt.expectedCount)
		})
	}
}
