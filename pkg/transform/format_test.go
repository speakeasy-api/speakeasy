package transform

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/speakeasy-api/openapi/openapi"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestFormat(t *testing.T) {
	t.Parallel()

	// Create a buffer to store the formatted spec
	var testInput bytes.Buffer
	var testOutput bytes.Buffer

	// Call FormatDocument to format the spec
	err := FormatDocument(context.Background(), "../../integration/resources/unformatted.yaml", true, &testInput)
	require.NoError(t, err)

	// Parse the formatted spec to verify it's valid
	_, _, err = openapi.Unmarshal(context.Background(), &testInput, openapi.WithSkipValidation())
	require.NoError(t, err)

	// Reset buffer position for comparison
	testInput.Reset()
	err = FormatDocument(context.Background(), "../../integration/resources/unformatted.yaml", true, &testInput)
	require.NoError(t, err)

	// Open the spec we expect to see to compare
	file, err := os.Open("../../integration/resources/formatted.yaml")
	require.NoError(t, err)
	defer file.Close()

	// Read the expected spec into a buffer
	reader := bufio.NewReader(file)
	_, _ = testOutput.ReadFrom(reader)
	require.NoError(t, err)

	var actual yaml.Node
	var expected yaml.Node

	err = yaml.Unmarshal(testInput.Bytes(), &actual)
	require.NoError(t, err)

	err = yaml.Unmarshal(testOutput.Bytes(), &expected)
	require.NoError(t, err)

	// Require the pre-formatted spec matches the expected spec
	require.Equal(t, expected, actual)
}
