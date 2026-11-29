package prompts

import (
	"context"

	config "github.com/speakeasy-api/sdk-gen-config"
	"github.com/speakeasy-api/sdk-gen-config/workflow"
)

type (
	formFunction    func(ctx context.Context, quickstart *Quickstart) (*QuickstartState, error)
	QuickstartState int
)

type Quickstart struct {
	WorkflowFile             *workflow.Workflow
	LanguageConfigs          map[string]*config.Configuration
	Defaults                 Defaults
	IsUsingSampleOpenAPISpec bool
	SDKName                  string
	SkipInteractive          bool
}

type Defaults struct {
	SchemaPath *string
	TargetType *string

	// SDK name in PascalCase (e.g., "MyCompanySDK")
	// The corresponding CLI flag is --name
	SDKName *string

	// Package name for the generated SDK (e.g., "my-company-sdk" for npm, Go module path for Go)
	// The corresponding CLI flag is --package-name
	PackageName *string

	// Whether to initialize a git repository in the output directory
	// The corresponding CLI flag is --init-git
	InitGit *bool
}

// Define constants using iota
const (
	Complete QuickstartState = iota
	SourceBase
	TargetBase
	ConfigBase
)

// TODO: Add Github Configuration Next
var StateMapping map[QuickstartState]formFunction = map[QuickstartState]formFunction{
	SourceBase: sourceBaseForm,
	TargetBase: targetBaseForm,
	ConfigBase: configBaseForm,
}
