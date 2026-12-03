package actions

import (
	"fmt"
	"os"

	"github.com/speakeasy-api/speakeasy/internal/ci/environment"

	"github.com/speakeasy-api/speakeasy/internal/ci/logging"
)

func setOutputs(outputs map[string]string) error {
	logging.Info("Setting outputs:")

	outputFile := os.Getenv("GITHUB_OUTPUT")

	f, err := os.OpenFile(outputFile, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("error opening output file: %w", err)
	}
	defer f.Close()

	for k, v := range outputs {
		err = printAndWriteString(f, fmt.Sprintf("%s=%s\n", k, v))
		if err != nil {
			return err
		}
	}

	return nil
}

func printAndWriteString(f *os.File, out string) error {
	fmt.Print(out)
	// Don't persist outputs to GH actions if we are in test mode
	if !environment.IsTestMode() {
		if _, err := f.WriteString(out); err != nil {
			return fmt.Errorf("error writing output: %w", err)
		}
	}
	return nil
}
