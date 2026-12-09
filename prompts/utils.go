package prompts

import (
	"fmt"
	"os"
	"slices"

	"github.com/speakeasy-api/speakeasy/internal/charm/styles"

	"github.com/speakeasy-api/huh"
	"github.com/speakeasy-api/openapi-generation/v2/pkg/generate"
	"github.com/speakeasy-api/sdk-gen-config/workflow"
)

var prioritySDKTargets = []string{
	"typescript",
	"python",
	"go",
	"java",
	"csharp",
	"php",
	"ruby",
}

func getSourcesFromWorkflow(inputWorkflow *workflow.Workflow) []string {
	var sources []string
	for key := range inputWorkflow.Sources {
		sources = append(sources, key)
	}
	return sources
}

func getCLITargetOptions() []huh.Option[string] {
	return []huh.Option[string]{
		huh.NewOption("CLI "+getMaturityDisplay(getTargetMaturity("cli")), "cli"),
	}
}

func getMCPTargetOptions() []huh.Option[string] {
	options := []huh.Option[string]{}
	targets := generate.GetSupportedMCPTargets()

	for _, target := range targets {
		if target.Target == "mcp-typescript" {
			options = append(options, huh.NewOption("TypeScript Server "+getMaturityDisplay(string(target.Maturity)), "mcp-typescript"))
		}
	}

	return options
}

func getSDKTargetOptions() []huh.Option[string] {
	options := []huh.Option[string]{}
	targets := generate.GetSupportedSDKTargets()

	// priority ordering
	for _, target := range prioritySDKTargets {
		for _, supportedTarget := range targets {
			if supportedTarget.Target == target {
				options = append(options, targetOption(supportedTarget.Target, string(supportedTarget.Maturity)))
				break
			}
		}
	}

	for _, target := range targets {
		if slices.Contains(prioritySDKTargets, target.Target) {
			continue
		}

		options = append(options, targetOption(target.Target, string(target.Maturity)))
	}

	return options
}

func getTerraformTargetOptions() []huh.Option[string] {
	return []huh.Option[string]{
		huh.NewOption("Go", "terraform"),
	}
}

func getTargetMaturity(target string) string {
	return generate.GetTargetNameMaturity(target)
}

func targetOption(target, maturity string) huh.Option[string] {
	return huh.NewOption(fmt.Sprintf("%s %s", getTargetDisplay(target), getMaturityDisplay(maturity)), target)
}

// hiddenTargetNames are valid generation targets that are intentionally
// omitted from user-facing target listings (e.g. the quickstart --target help
// text, which is published to the docs site). They remain fully supported for
// generation and validation via generate.GetSupportedTargetNames().
var hiddenTargetNames = map[string]bool{
	"unity": true,
}

func GetSupportedTargetNames() []string {
	var targetNames []string
	for _, name := range generate.GetSupportedTargetNames() {
		if hiddenTargetNames[name] {
			continue
		}
		targetNames = append(targetNames, name)
	}

	slices.Sort(targetNames)

	return targetNames
}

func getCurrentInputs(currentSource *workflow.Source) []string {
	var sources []string
	if currentSource != nil {
		for _, input := range currentSource.Inputs {
			sources = append(sources, input.Location.Reference())
		}
	}
	return sources
}

func HasExistingGeneration(dir string) bool {
	if _, err := os.Stat(dir + "/gen.yaml"); err == nil {
		return true
	}

	if _, err := os.Stat(dir + "/.speakeasy/gen.yaml"); err == nil {
		return true
	}

	return false
}

func getTargetDisplay(target string) string {
	switch target {
	case "cli":
		return "CLI"
	case "typescript":
		return "TypeScript"
	case "python":
		return "Python"
	case "go":
		return "Go"
	case "java":
		return "Java"
	case "csharp":
		return "C#"
	case "unity":
		return "Unity"
	case "php":
		return "PHP"
	case "postman":
		return "Postman"
	case "ruby":
		return "Ruby"
	case "rust":
		return "Rust"
	}

	return target
}

func getMaturityDisplay(maturity string) string {
	switch maturity {
	case "GA":
		return ""
	case "Beta":
		return styles.DimmedItalic.Render("beta")
	case "Alpha":
		return styles.DimmedItalic.Render("alpha")
	}

	return maturity
}
