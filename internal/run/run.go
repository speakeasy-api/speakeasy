package run

import (
	"bytes"
	"context"
	stdErrors "errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/samber/lo"
	"go.yaml.in/yaml/v3"

	"github.com/speakeasy-api/openapi-generation/v2/pkg/generate"
	"github.com/speakeasy-api/sdk-gen-config/workflow"
	core "github.com/speakeasy-api/speakeasy-core/auth"
	"github.com/speakeasy-api/speakeasy-core/errors"
	"github.com/speakeasy-api/speakeasy-core/events"
	cliauth "github.com/speakeasy-api/speakeasy/internal/auth"
	"github.com/speakeasy-api/speakeasy/internal/charm/styles"
	"github.com/speakeasy-api/speakeasy/internal/github"
	"github.com/speakeasy-api/speakeasy/internal/log"
	"github.com/speakeasy-api/speakeasy/internal/utils"
	"github.com/speakeasy-api/speakeasy/internal/workflowTracking"
	"github.com/speakeasy-api/versioning-reports/versioning"
)

const ErrNoRollback = errors.Error("failed with error that shouldn't be rolled back")

var (
	ensureTargets  = cliauth.EnsureTargets
	ensurePlatform = cliauth.EnsurePlatform
)

type SourceStep interface {
	Do(ctx context.Context, inputPath string) (string, error)
}

const speakeasySelf = "speakeasy-self"

func ParseSourcesAndTargets() ([]string, []string, error) {
	wf, _, err := utils.GetWorkflowAndDir()
	if err != nil {
		return nil, nil, err
	}

	if err := wf.Validate(generate.GetSupportedTargetNames()); err != nil {
		return nil, nil, err
	}

	targets := []string{}
	for targetID := range wf.Targets {
		targets = append(targets, targetID)
	}
	slices.Sort(targets)

	sources := []string{}
	for sourceID := range wf.Sources {
		sources = append(sources, sourceID)
	}
	slices.Sort(sources)

	return sources, targets, nil
}

func (w *Workflow) GetWorkflowFile() *workflow.Workflow {
	return &w.workflow
}

func (w *Workflow) RunWithVisualization(ctx context.Context) error {
	logger := log.From(ctx)
	var logs bytes.Buffer
	warnings := make([]string, 0)

	if w.BoostrapTests {
		msg := styles.MakeBoxed(styles.MakeBold(fmt.Sprintf("🚀 %s 🚀", styles.Info.Render("Bootstrapping Tests"))), styles.Colors.Green, lipgloss.Center)
		logger.Println(msg)
	}

	logCapture := logger.WithWriter(&logs).WithWarnCapture(&warnings) // Swallow but retain the logs to be displayed later, upon failure
	updatesChannel := make(chan workflowTracking.UpdateMsg)
	w.RootStep = workflowTracking.NewWorkflowStep("Workflow", logCapture, updatesChannel)

	var runErr error
	runFnCli := func() error {
		runCtx := log.With(ctx, logCapture)
		errInner := w.Run(runCtx)

		w.RootStep.Finalize(errInner == nil)

		if errInner != nil {
			runErr = errInner
			return errInner
		}

		return nil
	}

	err := w.RootStep.RunWithVisualization(runFnCli, updatesChannel)
	if err != nil {
		logger.Errorf("Workflow failed with error: %s", err)
	}

	w.criticalWarns = getCriticalWarnings(warnings)

	// Display error logs if the workflow failed
	if runErr != nil {
		logger.Errorf("Workflow failed with error: %s\n", runErr)

		output := strings.TrimSpace(logs.String())

		var lintErr *LintingError
		if errors.As(runErr, &lintErr) {
			output += styles.DimmedItalic.Render("\nRun `speakeasy lint openapi -s %s` to lint the OpenAPI document in isolation for ease of debugging.", lintErr.Document)
		}

		logger.PrintlnUnstyled(styles.MakeSection("Workflow run logs", output, styles.Colors.Grey))
	} else if len(w.criticalWarns) > 0 { // Display warning logs if the workflow succeeded with critical warnings
		s := strings.Join(w.criticalWarns, "\n")
		logger.PrintlnUnstyled(styles.MakeSection("Critical warnings found", strings.TrimSpace(s), styles.Colors.Yellow))
	}

	return stdErrors.Join(err, runErr)
}

func (w *Workflow) PrintSuccessSummary(ctx context.Context) {
	// Display success message if the workflow succeeded
	w.printSourceSuccessMessage(ctx)
	w.printTargetSuccessMessage(ctx)
	_ = w.printGenerationOverview(ctx)
}

func (w *Workflow) Run(ctx context.Context) error {
	ctx, workflowContextErr := w.prepareWorkflowContext(ctx)
	if workflowContextErr != nil {
		return fmt.Errorf("failed to prepare workflow context: %w", workflowContextErr)
	}

	startTime := time.Now()
	err := w.RunInner(ctx)
	w.Error = err
	w.Duration = time.Since(startTime)

	enrichTelemetryWithCompletedWorkflow(ctx, w)

	// Add execution ID as hidden comment at bottom of PR description
	if cliEvent := events.GetTelemetryEventFromContext(ctx); cliEvent != nil && cliEvent.ExecutionID != "" {
		_ = versioning.AddVersionReport(ctx, versioning.VersionReport{
			Key:      "execution_id",
			PRReport: github.ExecutionIDComment(cliEvent.ExecutionID),
			Priority: 0, // Lowest priority -- place at bottom
		})
	}

	// If there's an error and telemetry is not disabled, show repro message
	if err != nil && !utils.IsZeroTelemetryOrganization(ctx) {
		cliEvent := events.GetTelemetryEventFromContext(ctx)
		if cliEvent != nil && cliEvent.ExecutionID != "" && cliEvent.SourceNamespaceName != nil && *cliEvent.SourceNamespaceName != "" {
			logger := log.From(ctx)
			logger.Errorf("\nTo get help, send the following reproduction command to the Speakeasy team:")

			// Get org and workspace slugs from context
			orgSlug := core.GetOrgSlugFromContext(ctx)
			workspaceSlug := core.GetWorkspaceSlugFromContext(ctx)

			if orgSlug != "" && workspaceSlug != "" {
				logger.Errorf("\n    speakeasy repro %s_%s_%s\n", orgSlug, workspaceSlug, cliEvent.ExecutionID)
			} else {
				// Fallback if we can't get org/workspace info
				logger.Errorf("\n    speakeasy repro {org-slug}_{workspace-slug}_%s\n", cliEvent.ExecutionID)
			}
		}
	}

	return err
}

func (w *Workflow) prepareWorkflowContext(ctx context.Context) (context.Context, error) {
	targetTypes, err := w.selectedTargetTypes()
	if err != nil {
		return ctx, err
	}
	ctx, err = ensureTargets(ctx, targetTypes)
	if err != nil {
		return ctx, err
	}
	if w.requiresRegistry() {
		ctx, err = ensurePlatform(ctx)
		if err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

// requiresRegistry covers hard registry dependencies of the selected sources
// and targets only; best-effort interactions (source tracking, change reports,
// source publishing) skip when the registry is disabled.
func (w *Workflow) requiresRegistry() bool {
	if w.FrozenWorkflowLock {
		return true
	}
	targetIDs := []string{w.Target}
	if w.Target == "all" {
		targetIDs = lo.Keys(w.workflow.Targets)
	}
	sourceIDs := []string{w.Source}
	if w.Source == "all" {
		sourceIDs = lo.Keys(w.workflow.Sources)
	}
	for _, targetID := range targetIDs {
		if targetID == "" {
			continue
		}
		target, ok := w.workflow.Targets[targetID]
		if !ok {
			continue
		}
		if target.CodeSamples != nil && target.CodeSamples.Registry != nil &&
			(target.CodeSamples.Blocking == nil || *target.CodeSamples.Blocking) {
			return true
		}
		sourceIDs = append(sourceIDs, target.Source)
	}
	seenSources := make(map[string]struct{}, len(sourceIDs))
	for i := 0; i < len(sourceIDs); i++ {
		sourceID := sourceIDs[i]
		if sourceID == "" {
			continue
		}
		if _, ok := seenSources[sourceID]; ok {
			continue
		}
		seenSources[sourceID] = struct{}{}
		source, ok := w.workflow.Sources[sourceID]
		if !ok {
			continue
		}
		// A --source-location override replaces the source's inputs, so they
		// impose no registry requirement; overlays still apply.
		if w.SourceLocation == "" {
			for _, input := range source.Inputs {
				if input.IsSourceRef() {
					sourceIDs = append(sourceIDs, input.SourceRefName())
					continue
				}
				if input.IsSpeakeasyRegistry() {
					return true
				}
			}
		}
		for _, overlay := range source.Overlays {
			if overlay.Document != nil && overlay.Document.IsSpeakeasyRegistry() {
				return true
			}
		}
	}
	return false
}

func (w *Workflow) selectedTargetTypes() ([]string, error) {
	if w.Source != "" && w.Target != "" {
		return nil, fmt.Errorf("cannot specify both a target and a source")
	}

	targetIDs := []string{w.Target}
	if w.Target == "all" {
		targetIDs = lo.Keys(w.workflow.Targets)
	}
	targetTypes := make([]string, 0, len(targetIDs))
	seenTargetTypes := make(map[string]struct{}, len(targetIDs))
	for _, targetID := range targetIDs {
		if targetID == "" {
			continue
		}
		target, ok := w.workflow.Targets[targetID]
		if !ok {
			return nil, fmt.Errorf("target '%s' not found", targetID)
		}
		if _, ok := seenTargetTypes[target.Target]; ok {
			continue
		}
		seenTargetTypes[target.Target] = struct{}{}
		targetTypes = append(targetTypes, target.Target)
	}
	slices.Sort(targetTypes)
	return targetTypes, nil
}

func (w *Workflow) RunInner(ctx context.Context) error {
	sourceIDs := []string{w.Source}
	if w.Source == "all" {
		sourceIDs = lo.Keys(w.workflow.Sources)
	}
	targetIDs := []string{w.Target}
	if w.Target == "all" {
		targetIDs = lo.Keys(w.workflow.Targets)
	}
	if w.SetVersion != "" && len(targetIDs) > 1 {
		return fmt.Errorf("cannot manually apply a version when more than one target is specified ")
	}

	if w.SourceLocation != "" && len(sourceIDs) > 1 {
		return fmt.Errorf("cannot specify a source location when more than one source is required")
	}

	for _, sourceID := range sourceIDs {
		if sourceID == "" {
			continue
		}
		if _, ok := w.workflow.Sources[sourceID]; !ok {
			return fmt.Errorf("source '%s' not found", sourceID)
		}
		_, _, err := w.RunSource(ctx, w.RootStep, sourceID, "", "")
		if err != nil {
			return err
		}
	}

	for _, targetID := range targetIDs {
		if targetID == "" {
			continue
		}
		_, _, err := w.runTarget(ctx, targetID)
		if err != nil {
			return err
		}
	}

	if !w.SkipCleanup {
		w.RootStep.NewSubstep("Cleaning Up")
		w.Cleanup()
	}

	if err := workflow.SaveLockfile(w.ProjectDir, w.lockfile); err != nil {
		return err
	}
	return nil
}

func (w *Workflow) Cleanup() {
	_ = os.RemoveAll(workflow.GetTempDir())
}

func (w *Workflow) printGenerationOverview(ctx context.Context) error {
	logger := log.From(ctx)

	t, err := getTarget(w.Target)
	if err != nil {
		return err
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return err
	}
	tOut := workingDirectory
	if t.Output != nil && *t.Output != "" && *t.Output != "." {
		tOut = *t.Output
	}
	if w.Target == "all" {
		tOut = "the paths specified in workflow.yaml"
	}

	additionalLines := []string{
		fmt.Sprintf("⏲ Generated in %.1f Seconds", w.Duration.Seconds()),
		"✎ Output written to " + tOut,
	}

	if w.FromQuickstart {
		additionalLines = append(additionalLines, "Regenerate your target with `speakeasy run`!")
		additionalLines = append(additionalLines, "Review all targets with `speakeasy status`.")
	}

	// Covers the case where code samples are configured to be written to a local file
	if t.CodeSamples != nil && t.CodeSamples.Output != "" {
		additionalLines = append(additionalLines, fmt.Sprintf("Code samples overlay file written to %s", t.CodeSamples.Output))
		// Covers the case where code samples are configured to be published to a registry URI
	} else if t.CodeSamples != nil && t.CodeSamples.Registry != nil {
		additionalLines = append(additionalLines, fmt.Sprintf("Code samples uploaded to: %s", string(t.CodeSamples.Registry.Location)))
	}

	if len(w.criticalWarns) > 0 {
		additionalLines = append(additionalLines, "⚠ Critical warnings found. Please review the logs above.")
	}

	msg := styles.RenderSuccessMessage(
		"Generation Summary",
		additionalLines...,
	)
	logger.Println(msg)

	if len(w.OperationsRemoved) > 0 && w.FromQuickstart {
		lines := []string{
			"To fix validation issues use `speakeasy validate openapi`.",
			"The generated SDK omits the following operations:",
		}
		lines = append(lines, groupInvalidOperations(w.OperationsRemoved)...)

		msg := styles.RenderInstructionalError(
			"⚠ Validation issues detected in provided OpenAPI spec",
			lines...,
		)
		logger.Println(msg + "\n\n")
	}

	if w.generationAccess != nil && !w.generationAccess.AccessAllowed {
		msg := styles.RenderInfoMessage(
			"🚀 Time to Upgrade 🚀\n",
			strings.Split(w.generationAccess.Message, "\n")...,
		)
		logger.Println("\n\n" + msg)
	}

	return nil
}

func enrichTelemetryWithCompletedWorkflow(ctx context.Context, w *Workflow) {
	cliEvent := events.GetTelemetryEventFromContext(ctx)
	if cliEvent != nil {
		mermaid, _ := w.RootStep.ToMermaidDiagram()
		cliEvent.MermaidDiagram = &mermaid
		lastStep := w.RootStep.LastStepToString()
		cliEvent.LastStep = &lastStep
		if w.lockfile != nil {
			lockFileBytes, _ := yaml.Marshal(w.lockfile)
			lockFileString := string(lockFileBytes)
			cliEvent.WorkflowLockPostRaw = &lockFileString
		}
		if w.lockfileOld != nil {
			lockFileOldBytes, _ := yaml.Marshal(w.lockfileOld)
			lockFileOldString := string(lockFileOldBytes)
			cliEvent.WorkflowLockPreRaw = &lockFileOldString
		}
		// Capture the workflow YAML content
		workflowBytes, _ := yaml.Marshal(w.workflow)
		workflowString := string(workflowBytes)
		cliEvent.WorkflowPostRaw = &workflowString

		// Set the original workflow content if available
		if w.workflowRaw != "" {
			cliEvent.WorkflowPreRaw = &w.workflowRaw
		}
	}
}
