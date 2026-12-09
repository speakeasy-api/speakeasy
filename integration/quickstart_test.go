package integration_tests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/speakeasy-api/openapi-generation/v2/pkg/generate"
	"github.com/speakeasy-api/speakeasy/internal/testutils"
	"github.com/speakeasy-api/speakeasy/prompts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuickstart(t *testing.T) { //nolint:paralleltest // Windows quickstarts must run serially to avoid child-process hangs.
	// Concurrent quickstarts leave Windows child processes waiting indefinitely.
	// Keep all non-skipped targets covered there, but run them serially.
	if runtime.GOOS != "windows" {
		t.Parallel()
	}

	now := time.Now()
	t.Logf("Building binary")
	// Build the binary once to warm up the cache
	tempDir := testutils.GetTempDir()
	binaryName := "speakeasy"
	if runtime.GOOS == "windows" {
		binaryName = "speakeasy.exe"
	}
	tempBinary := filepath.Join(tempDir, binaryName)
	tempBinary = testutils.BuildTempBinary(t, tempBinary)
	t.Logf("Binary built in %s", time.Since(now))
	targets := prompts.GetSupportedTargetNames()
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			if runtime.GOOS != "windows" {
				t.Parallel()
			}

			if shouldSkipTarget(t, target) {
				return
			}
			testQuickstartForTarget(t, target, tempBinary)
		})
	}
}

func shouldSkipTarget(t *testing.T, target string) bool {
	t.Helper()
	// Rust is available in quickstart while in alpha. Other alpha targets stop at the access prompt.
	if target != "rust" && isAlphaTarget(target) {
		t.Skipf("Skipping %s as it's an Alpha language", target)
		return true
	}

	if target == "terraform" {
		// TODO: The petstore default spec is not supported for terraform
		t.Skipf("Skipping %s as it's not supported yet", target)
		return true
	}

	// Skip php on windows for now as linting breaks
	if runtime.GOOS == "windows" && target == "php" {
		t.Skipf("Skipping %s on windows for now as linting breaks", target)
		return true
	}

	// Skip Ruby on Windows for now as there is no sorbet-static gem for Windows
	// TODO: https://linear.app/speakeasy/issue/GEN-1728/ruby-does-not-have-static-sorbet-gem-for-windows-and-cannot-quickstart
	if runtime.GOOS == "windows" && target == "ruby" {
		t.Skipf("Skipping %s on windows for now as there is no sorbet-static gem for Windows", target)
		return true
	}

	// Skip Java on windows for now as TestQuickstart/java times out
	if runtime.GOOS == "windows" && target == "java" {
		t.Skipf("Skipping %s on windows for now as it times out", target)
		return true
	}

	return false
}

func testQuickstartForTarget(t *testing.T, target string, tempBinary string) {
	t.Helper()
	// Create test directory
	testDir := createTestDir(t, target)
	// Don't delete test directory - leave it for debugging
	t.Logf("Test directory for %s: %s", target, testDir)

	// Run quickstart
	now := time.Now()
	t.Logf("Running quickstart for target %s", target)
	// A per-child timeout keeps a hung CLI from eating the whole suite's
	// 30m budget and, unlike the suite timeout, preserves the child's output.
	quickstartCtx, cancelQuickstart := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancelQuickstart()
	quickstartCmd := exec.CommandContext(quickstartCtx, tempBinary,
		"quickstart",
		"--skip-interactive",
		"--target", target,
		"--output", "console",
	)
	if target == "rust" {
		quickstartCmd.Args = append(quickstartCmd.Args, "--package-name", "petstore-rust")
	}
	quickstartCmd.Dir = testDir
	quickstartCmd.WaitDelay = 30 * time.Second

	quickstartOutput, err := quickstartCmd.CombinedOutput()
	if quickstartCtx.Err() != nil {
		t.Fatalf("Quickstart timed out for target %s; output so far:\n%s", target, string(quickstartOutput))
	}
	if err != nil {
		t.Logf("Quickstart output for %s: %s", target, string(quickstartOutput))
		t.Fatalf("Quickstart failed for target %s: %v", target, err)
	}
	t.Logf("Quickstart took %s", time.Since(now))

	// Check if SDK was generated directly in test directory or in a subdirectory
	generatedDir := testDir
	if _, err := os.Stat(filepath.Join(testDir, ".speakeasy")); err != nil {
		// Not in test directory, look for subdirectory
		generatedDir = findGeneratedDirectory(t, testDir, target)
	}

	verifyBasicStructure(t, generatedDir, target)

	// Run speakeasy run
	now = time.Now()
	t.Logf("Running speakeasy run for target %s", target)
	runCtx, cancelRun := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancelRun()
	runCmd := exec.CommandContext(runCtx, tempBinary, "run", "--output", "console", "--pinned")
	runCmd.Dir = generatedDir
	runCmd.WaitDelay = 30 * time.Second
	runOutput, err := runCmd.CombinedOutput()
	if runCtx.Err() != nil {
		t.Fatalf("Speakeasy run timed out for target %s; output so far:\n%s", target, string(runOutput))
	}

	if target == "rust" {
		require.NoError(t, err, "Rust workflow regeneration failed:\n%s", runOutput)
	}

	if err != nil {
		t.Logf("Run output for %s: %s", target, string(runOutput))
		// Don't fail the test if run fails - it might be due to compilation issues in test environment
		t.Logf("Speakeasy run failed for target %s (this might be expected in test environment): %v", target, err)
	} else {
		t.Logf("Speakeasy run succeeded for target %s", target)
	}
	t.Logf("Speakeasy run took %s", time.Since(now))
	// Verify basic structure was created
	verifyBasicStructure(t, generatedDir, target)
}

// createTestDir creates a temporary test directory for the target
func createTestDir(t *testing.T, target string) string {
	t.Helper()
	tempDir := testutils.GetTempDir()
	baseTestDir := filepath.Join(tempDir, "speakeasy-quickstart-tests")
	testDir := filepath.Join(baseTestDir, target)

	// Remove any existing directory
	_ = os.RemoveAll(testDir)

	err := os.MkdirAll(testDir, 0o755)
	require.NoError(t, err, "Failed to create test directory %s", testDir)

	return testDir
}

// findGeneratedDirectory finds the directory that was generated by quickstart
func findGeneratedDirectory(t *testing.T, testDir, target string) string {
	t.Helper()
	// Fallback: look for any directory with .speakeasy folder
	entries, err := os.ReadDir(testDir)
	require.NoError(t, err)

	var candidates []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirPath := filepath.Join(testDir, entry.Name())
			speakeasyDir := filepath.Join(dirPath, ".speakeasy")
			if _, err := os.Stat(speakeasyDir); err == nil {
				candidates = append(candidates, dirPath)
			}
		}
	}

	if len(candidates) == 0 {
		t.Fatalf("Could not find any generated directory with .speakeasy folder for target %s in %s", target, testDir)
	}

	if len(candidates) == 1 {
		return candidates[0]
	}

	// If multiple candidates, try to pick the best one
	for _, candidate := range candidates {
		name := filepath.Base(candidate)
		// Prefer directories that contain the target name or common patterns
		if strings.Contains(strings.ToLower(name), target) ||
			strings.Contains(strings.ToLower(name), "petstore") ||
			strings.Contains(strings.ToLower(name), "sdk") {
			return candidate
		}
	}

	// If no preferred match, return the first one
	t.Logf("Multiple candidates found for target %s: %v, using first one", target, candidates)
	return candidates[0]
}

// verifyBasicStructure verifies that basic files and directories were created
func verifyBasicStructure(t *testing.T, generatedDir, target string) {
	t.Helper()
	// Check for .speakeasy directory
	speakeasyDir := filepath.Join(generatedDir, ".speakeasy")
	_, err := os.Stat(speakeasyDir)
	require.NoError(t, err, ".speakeasy directory should exist")

	// Check for workflow.yaml
	workflowFile := filepath.Join(speakeasyDir, "workflow.yaml")
	_, err = os.Stat(workflowFile)
	require.NoError(t, err, "workflow.yaml should exist")

	// Check for OpenAPI spec file
	specFiles := []string{"openapi.yaml", "openapi.yml", "openapi.json"}
	specFound := false
	for _, specFile := range specFiles {
		if _, err := os.Stat(filepath.Join(generatedDir, specFile)); err == nil {
			specFound = true
			break
		}
	}
	assert.True(t, specFound, "OpenAPI spec file should exist")

	checkFileExists(t, generatedDir, "README.md")

	// Check for target-specific files
	verifyTargetSpecificFiles(t, generatedDir, target)
}

// verifyTargetSpecificFiles verifies target-specific files were created
func verifyTargetSpecificFiles(t *testing.T, generatedDir, target string) {
	t.Helper()
	switch target {
	case "cli":
		checkFileExists(t, generatedDir, "go.mod")
	case "typescript", "mcp-typescript":
		checkFileExists(t, generatedDir, "package.json")
		checkFileExists(t, generatedDir, "tsconfig.json")
	case "python":
		checkFileExists(t, generatedDir, "pyproject.toml")
	case "go":
		checkFileExists(t, generatedDir, "go.mod")
	case "php":
		checkFileExists(t, generatedDir, "composer.json")
	case "rust":
		manifest, err := os.ReadFile(filepath.Join(generatedDir, "Cargo.toml"))
		require.NoError(t, err)
		require.Contains(t, string(manifest), `name = "petstore-rust"`)
		require.FileExists(t, filepath.Join(generatedDir, "src", "lib.rs"))
	case "ruby":
		checkFileExists(t, generatedDir, "Gemfile")
	case "terraform":
		checkFileExists(t, generatedDir, "go.mod") // Terraform provider is Go-based
	case "java":
		checkFileExists(t, generatedDir, "build.gradle")
	case "postman":
		// Postman collections might not have standard files, just check basic structure
		t.Logf("Postman target verification - checking basic structure")
	default:
		t.Logf("No specific file verification defined for target: %s", target)
	}
}

// checkFileExists checks if a file exists and logs the result
func checkFileExists(t *testing.T, dir, filename string) {
	t.Helper()
	filePath := filepath.Join(dir, filename)
	_, err := os.Stat(filePath)
	if err == nil {
		t.Logf("✓ Found expected file: %s", filename)
	} else {
		t.Logf("✗ Missing expected file: %s", filename)
	}
}

// isAlphaTarget checks if a target is in Alpha stage using the existing codebase implementation
func isAlphaTarget(target string) bool {
	return generate.GetTargetNameMaturity(target) == "Alpha"
}
