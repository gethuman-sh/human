package claude

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gethuman-sh/human/errors"
)

//go:embed embed/human-plan-skill.md
var skillContent []byte

//go:embed embed/human-planner-agent.md
var agentContent []byte

//go:embed embed/plan-verify-code-agent.md
var planVerifyCodeAgentContent []byte

//go:embed embed/plan-verify-docs-agent.md
var planVerifyDocsAgentContent []byte

//go:embed embed/human-ready-skill.md
var readySkillContent []byte

//go:embed embed/human-ready-agent.md
var readyAgentContent []byte

//go:embed embed/human-ticket-review-skill.md
var ticketReviewSkillContent []byte

//go:embed embed/human-ticket-reviewer-agent.md
var ticketReviewerAgentContent []byte

//go:embed embed/human-bug-plan-skill.md
var bugPlanSkillContent []byte

//go:embed embed/human-bug-analyzer-agent.md
var bugAnalyzerAgentContent []byte

//go:embed embed/human-review-skill.md
var reviewSkillContent []byte

//go:embed embed/human-reviewer-agent.md
var reviewerAgentContent []byte

//go:embed embed/human-pr-reviewer-agent.md
var prReviewerAgentContent []byte

//go:embed embed/human-pr-fixer-agent.md
var prFixerAgentContent []byte

//go:embed embed/human-pr-review-skill.md
var prReviewSkillContent []byte

//go:embed embed/human-pr-fix-skill.md
var prFixSkillContent []byte

//go:embed embed/human-deploy-fixer-agent.md
var deployFixerAgentContent []byte

//go:embed embed/human-deploy-fix-skill.md
var deployFixSkillContent []byte

//go:embed embed/human-done-agent.md
var doneAgentContent []byte

//go:embed embed/human-execute-skill.md
var executeSkillContent []byte

//go:embed embed/human-executor-agent.md
var executorAgentContent []byte

//go:embed embed/human-findbugs-skill.md
var findbugsSkillContent []byte

//go:embed embed/human-relate-skill.md
var relateSkillContent []byte

//go:embed embed/human-idea-draft-skill.md
var ideaDraftSkillContent []byte

//go:embed embed/findbugs-recon-agent.md
var findbugsReconAgentContent []byte

//go:embed embed/findbugs-logic-agent.md
var findbugsLogicAgentContent []byte

//go:embed embed/findbugs-errors-agent.md
var findbugsErrorsAgentContent []byte

//go:embed embed/findbugs-concurrency-agent.md
var findbugsConcurrencyAgentContent []byte

//go:embed embed/findbugs-api-agent.md
var findbugsAPIAgentContent []byte

//go:embed embed/findbugs-time-agent.md
var findbugsTimeAgentContent []byte

//go:embed embed/findbugs-lifecycle-agent.md
var findbugsLifecycleAgentContent []byte

//go:embed embed/findbugs-triage-agent.md
var findbugsTriageAgentContent []byte

//go:embed embed/human-security-skill.md
var securitySkillContent []byte

//go:embed embed/security-surface-agent.md
var securitySurfaceAgentContent []byte

//go:embed embed/security-injection-agent.md
var securityInjectionAgentContent []byte

//go:embed embed/security-auth-agent.md
var securityAuthAgentContent []byte

//go:embed embed/security-secrets-agent.md
var securitySecretsAgentContent []byte

//go:embed embed/security-deps-agent.md
var securityDepsAgentContent []byte

//go:embed embed/security-infra-agent.md
var securityInfraAgentContent []byte

//go:embed embed/security-ssrf-agent.md
var securitySSRFAgentContent []byte

//go:embed embed/security-deserialization-agent.md
var securityDeserializationAgentContent []byte

//go:embed embed/security-promptinjection-agent.md
var securityPromptInjectionAgentContent []byte

//go:embed embed/security-abuse-agent.md
var securityAbuseAgentContent []byte

//go:embed embed/security-privacy-agent.md
var securityPrivacyAgentContent []byte

//go:embed embed/security-chains-agent.md
var securityChainsAgentContent []byte

//go:embed embed/security-triage-agent.md
var securityTriageAgentContent []byte

//go:embed embed/human-brainstorm-skill.md
var brainstormSkillContent []byte

//go:embed embed/brainstorm-recon-agent.md
var brainstormReconAgentContent []byte

//go:embed embed/brainstorm-codebase-agent.md
var brainstormCodebaseAgentContent []byte

//go:embed embed/brainstorm-trajectory-agent.md
var brainstormTrajectoryAgentContent []byte

//go:embed embed/brainstorm-opportunities-agent.md
var brainstormOpportunitiesAgentContent []byte

//go:embed embed/brainstorm-triage-agent.md
var brainstormTriageAgentContent []byte

//go:embed embed/human-ideate-skill.md
var ideateSkillContent []byte

//go:embed embed/human-ideator-agent.md
var ideatorAgentContent []byte

//go:embed embed/human-sprint-skill.md
var sprintSkillContent []byte

//go:embed embed/human-gardening-skill.md
var gardeningSkillContent []byte

//go:embed embed/human-deps-skill.md
var depsSkillContent []byte

//go:embed embed/deps-recon-agent.md
var depsReconAgentContent []byte

//go:embed embed/deps-scan-agent.md
var depsScanAgentContent []byte

//go:embed embed/deps-upgrader-agent.md
var depsUpgraderAgentContent []byte

//go:embed embed/human-refactor-skill.md
var refactorSkillContent []byte

//go:embed embed/human-refactorer-agent.md
var refactorerAgentContent []byte

//go:embed embed/gardening-survey-agent.md
var gardeningSurveyAgentContent []byte

//go:embed embed/gardening-architecture-agent.md
var gardeningArchitectureAgentContent []byte

//go:embed embed/gardening-domain-agent.md
var gardeningDomainAgentContent []byte

//go:embed embed/gardening-maintainability-agent.md
var gardeningMaintainabilityAgentContent []byte

//go:embed embed/gardening-performance-agent.md
var gardeningPerformanceAgentContent []byte

//go:embed embed/gardening-duplication-agent.md
var gardeningDuplicationAgentContent []byte

//go:embed embed/gardening-complexity-agent.md
var gardeningComplexityAgentContent []byte

//go:embed embed/gardening-hygiene-agent.md
var gardeningHygieneAgentContent []byte

//go:embed embed/gardening-triage-agent.md
var gardeningTriageAgentContent []byte

//go:embed embed/human-autofix-skill.md
var autofixSkillContent []byte

//go:embed embed/human-bug-triage-agent.md
var bugTriageAgentContent []byte

//go:embed embed/human-preflight-agent.md
var preflightAgentContent []byte

//go:embed embed/human-second-opinion-agent.md
var secondOpinionAgentContent []byte

//go:embed embed/human-verdict-skeptic-agent.md
var verdictSkepticAgentContent []byte

//go:embed embed/human-bug-fixer-agent.md
var bugFixerAgentContent []byte

//go:embed embed/human-bug-verify-agent.md
var bugVerifyAgentContent []byte

//go:embed embed/human-security-fix-skill.md
var securityFixSkillContent []byte

//go:embed embed/human-security-triage-agent.md
var humanSecurityTriageAgentContent []byte

//go:embed embed/human-security-verify-agent.md
var humanSecurityVerifyAgentContent []byte

//go:embed embed/codenav-skill.md
var codenavSkillContent []byte

//go:embed embed/human-features-skill.md
var featuresSkillContent []byte

//go:embed embed/features-recon-agent.md
var featuresReconAgentContent []byte

//go:embed embed/features-synthesis-agent.md
var featuresSynthesisAgentContent []byte

//go:embed embed/human-mockups-skill.md
var mockupsSkillContent []byte

var userHomeDir = os.UserHomeDir

// FileWriter abstracts filesystem operations for testability.
type FileWriter interface {
	MkdirAll(path string, perm os.FileMode) error
	WriteFile(name string, data []byte, perm os.FileMode) error
	ReadFile(name string) ([]byte, error)
	Remove(name string) error
}

// OSFileWriter implements FileWriter using the os package.
type OSFileWriter struct{}

func (OSFileWriter) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (OSFileWriter) WriteFile(name string, data []byte, perm os.FileMode) error {
	return os.WriteFile(name, data, perm)
}

func (OSFileWriter) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(name))
}

func (OSFileWriter) Remove(name string) error {
	return os.Remove(filepath.Clean(name))
}

// retiredFiles were installed by an earlier version and are no longer shipped.
// An agent left behind is still offered to every dispatch that names it, with
// instructions nobody maintains, so install takes it away like it puts the
// current ones in place.
var retiredFiles = []string{
	filepath.Join("agents", "gardening-structure.md"),
}

// removeRetired deletes the retired files under baseDir. A file that is not
// there is the normal case, not an error.
func removeRetired(w io.Writer, fw FileWriter, baseDir string) error {
	for _, rel := range retiredFiles {
		dest := filepath.Join(baseDir, rel)
		if _, err := fw.ReadFile(dest); err != nil {
			continue
		}
		if err := fw.Remove(dest); err != nil {
			return errors.WrapWithDetails(err, "removing retired file", "path", dest)
		}
		_, _ = fmt.Fprintf(w, "  Removed retired %s\n", dest)
	}
	return nil
}

type embeddedFile struct {
	content []byte
	relPath string
}

// Install writes the Claude Code skill and agent files to disk.
// When personal is true, files are written under ~/.claude/ instead of .claude/.
func Install(w io.Writer, fw FileWriter, personal bool) error {
	baseDir := ".claude"
	if personal {
		home, err := userHomeDir()
		if err != nil {
			return errors.WrapWithDetails(err, "resolving home directory")
		}
		baseDir = filepath.Join(home, ".claude")
	}

	files := []embeddedFile{
		{content: skillContent, relPath: filepath.Join("skills", "human-plan", "SKILL.md")},
		{content: agentContent, relPath: filepath.Join("agents", "human-planner.md")},
		{content: planVerifyCodeAgentContent, relPath: filepath.Join("agents", "plan-verify-code.md")},
		{content: planVerifyDocsAgentContent, relPath: filepath.Join("agents", "plan-verify-docs.md")},
		{content: readySkillContent, relPath: filepath.Join("skills", "human-ready", "SKILL.md")},
		{content: readyAgentContent, relPath: filepath.Join("agents", "human-ready.md")},
		{content: ticketReviewSkillContent, relPath: filepath.Join("skills", "human-ticket-review", "SKILL.md")},
		{content: ticketReviewerAgentContent, relPath: filepath.Join("agents", "human-ticket-reviewer.md")},
		{content: bugPlanSkillContent, relPath: filepath.Join("skills", "human-bug-plan", "SKILL.md")},
		{content: bugAnalyzerAgentContent, relPath: filepath.Join("agents", "human-bug-analyzer.md")},
		{content: reviewSkillContent, relPath: filepath.Join("skills", "human-review", "SKILL.md")},
		{content: reviewerAgentContent, relPath: filepath.Join("agents", "human-reviewer.md")},
		{content: prReviewerAgentContent, relPath: filepath.Join("agents", "human-pr-reviewer.md")},
		{content: prFixerAgentContent, relPath: filepath.Join("agents", "human-pr-fixer.md")},
		{content: prReviewSkillContent, relPath: filepath.Join("skills", "human-pr-review", "SKILL.md")},
		{content: prFixSkillContent, relPath: filepath.Join("skills", "human-pr-fix", "SKILL.md")},
		{content: deployFixerAgentContent, relPath: filepath.Join("agents", "human-deploy-fixer.md")},
		{content: deployFixSkillContent, relPath: filepath.Join("skills", "human-deploy-fix", "SKILL.md")},
		{content: doneAgentContent, relPath: filepath.Join("agents", "human-done.md")},
		{content: executeSkillContent, relPath: filepath.Join("skills", "human-execute", "SKILL.md")},
		{content: executorAgentContent, relPath: filepath.Join("agents", "human-executor.md")},
		{content: findbugsSkillContent, relPath: filepath.Join("skills", "human-findbugs", "SKILL.md")},
		{content: relateSkillContent, relPath: filepath.Join("skills", "human-relate", "SKILL.md")},
		{content: ideaDraftSkillContent, relPath: filepath.Join("skills", "human-idea-draft", "SKILL.md")},
		{content: findbugsReconAgentContent, relPath: filepath.Join("agents", "findbugs-recon.md")},
		{content: findbugsLogicAgentContent, relPath: filepath.Join("agents", "findbugs-logic.md")},
		{content: findbugsErrorsAgentContent, relPath: filepath.Join("agents", "findbugs-errors.md")},
		{content: findbugsConcurrencyAgentContent, relPath: filepath.Join("agents", "findbugs-concurrency.md")},
		{content: findbugsAPIAgentContent, relPath: filepath.Join("agents", "findbugs-api.md")},
		{content: findbugsTimeAgentContent, relPath: filepath.Join("agents", "findbugs-time.md")},
		{content: findbugsLifecycleAgentContent, relPath: filepath.Join("agents", "findbugs-lifecycle.md")},
		{content: findbugsTriageAgentContent, relPath: filepath.Join("agents", "findbugs-triage.md")},
		{content: securitySkillContent, relPath: filepath.Join("skills", "human-security", "SKILL.md")},
		{content: securitySurfaceAgentContent, relPath: filepath.Join("agents", "security-surface.md")},
		{content: securityInjectionAgentContent, relPath: filepath.Join("agents", "security-injection.md")},
		{content: securityAuthAgentContent, relPath: filepath.Join("agents", "security-auth.md")},
		{content: securitySecretsAgentContent, relPath: filepath.Join("agents", "security-secrets.md")},
		{content: securityDepsAgentContent, relPath: filepath.Join("agents", "security-deps.md")},
		{content: securityInfraAgentContent, relPath: filepath.Join("agents", "security-infra.md")},
		{content: securitySSRFAgentContent, relPath: filepath.Join("agents", "security-ssrf.md")},
		{content: securityDeserializationAgentContent, relPath: filepath.Join("agents", "security-deserialization.md")},
		{content: securityPromptInjectionAgentContent, relPath: filepath.Join("agents", "security-promptinjection.md")},
		{content: securityAbuseAgentContent, relPath: filepath.Join("agents", "security-abuse.md")},
		{content: securityPrivacyAgentContent, relPath: filepath.Join("agents", "security-privacy.md")},
		{content: securityChainsAgentContent, relPath: filepath.Join("agents", "security-chains.md")},
		{content: securityTriageAgentContent, relPath: filepath.Join("agents", "security-triage.md")},
		{content: brainstormSkillContent, relPath: filepath.Join("skills", "human-brainstorm", "SKILL.md")},
		{content: brainstormReconAgentContent, relPath: filepath.Join("agents", "brainstorm-recon.md")},
		{content: brainstormCodebaseAgentContent, relPath: filepath.Join("agents", "brainstorm-codebase.md")},
		{content: brainstormTrajectoryAgentContent, relPath: filepath.Join("agents", "brainstorm-trajectory.md")},
		{content: brainstormOpportunitiesAgentContent, relPath: filepath.Join("agents", "brainstorm-opportunities.md")},
		{content: brainstormTriageAgentContent, relPath: filepath.Join("agents", "brainstorm-triage.md")},
		{content: ideateSkillContent, relPath: filepath.Join("skills", "human-ideate", "SKILL.md")},
		{content: ideatorAgentContent, relPath: filepath.Join("agents", "human-ideator.md")},
		{content: sprintSkillContent, relPath: filepath.Join("skills", "human-sprint", "SKILL.md")},
		{content: gardeningSkillContent, relPath: filepath.Join("skills", "human-gardening", "SKILL.md")},
		{content: gardeningSurveyAgentContent, relPath: filepath.Join("agents", "gardening-survey.md")},
		{content: gardeningArchitectureAgentContent, relPath: filepath.Join("agents", "gardening-architecture.md")},
		{content: gardeningDomainAgentContent, relPath: filepath.Join("agents", "gardening-domain.md")},
		{content: gardeningMaintainabilityAgentContent, relPath: filepath.Join("agents", "gardening-maintainability.md")},
		{content: gardeningPerformanceAgentContent, relPath: filepath.Join("agents", "gardening-performance.md")},
		{content: gardeningDuplicationAgentContent, relPath: filepath.Join("agents", "gardening-duplication.md")},
		{content: gardeningComplexityAgentContent, relPath: filepath.Join("agents", "gardening-complexity.md")},
		{content: gardeningHygieneAgentContent, relPath: filepath.Join("agents", "gardening-hygiene.md")},
		{content: gardeningTriageAgentContent, relPath: filepath.Join("agents", "gardening-triage.md")},
		{content: depsSkillContent, relPath: filepath.Join("skills", "human-deps", "SKILL.md")},
		{content: depsReconAgentContent, relPath: filepath.Join("agents", "deps-recon.md")},
		{content: depsScanAgentContent, relPath: filepath.Join("agents", "deps-scan.md")},
		{content: depsUpgraderAgentContent, relPath: filepath.Join("agents", "deps-upgrader.md")},
		{content: refactorSkillContent, relPath: filepath.Join("skills", "human-refactor", "SKILL.md")},
		{content: refactorerAgentContent, relPath: filepath.Join("agents", "human-refactorer.md")},
		{content: autofixSkillContent, relPath: filepath.Join("skills", "human-autofix", "SKILL.md")},
		{content: bugTriageAgentContent, relPath: filepath.Join("agents", "human-bug-triage.md")},
		{content: preflightAgentContent, relPath: filepath.Join("agents", "human-preflight.md")},
		{content: secondOpinionAgentContent, relPath: filepath.Join("agents", "human-second-opinion.md")},
		{content: verdictSkepticAgentContent, relPath: filepath.Join("agents", "human-verdict-skeptic.md")},
		{content: bugFixerAgentContent, relPath: filepath.Join("agents", "human-bug-fixer.md")},
		{content: bugVerifyAgentContent, relPath: filepath.Join("agents", "human-bug-verify.md")},
		{content: securityFixSkillContent, relPath: filepath.Join("skills", "human-security-fix", "SKILL.md")},
		{content: humanSecurityTriageAgentContent, relPath: filepath.Join("agents", "human-security-triage.md")},
		{content: humanSecurityVerifyAgentContent, relPath: filepath.Join("agents", "human-security-verify.md")},
		{content: codenavSkillContent, relPath: filepath.Join("skills", "codenav", "SKILL.md")},
		{content: featuresSkillContent, relPath: filepath.Join("skills", "human-features", "SKILL.md")},
		{content: featuresReconAgentContent, relPath: filepath.Join("agents", "features-recon.md")},
		{content: featuresSynthesisAgentContent, relPath: filepath.Join("agents", "features-synthesis.md")},
		{content: mockupsSkillContent, relPath: filepath.Join("skills", "human-mockups", "SKILL.md")},
	}

	for _, f := range files {
		dest := filepath.Join(baseDir, f.relPath)

		if err := fw.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return errors.WrapWithDetails(err, "creating directory",
				"path", filepath.Dir(dest))
		}

		_, err := fw.ReadFile(dest)
		action := "Created"
		if err == nil {
			action = "Overwriting"
		}

		body, err := expandIncludes(f.content)
		if err != nil {
			return errors.WrapWithDetails(err, "expanding shared fragments", "path", dest)
		}

		if err := fw.WriteFile(dest, body, 0o644); err != nil {
			return errors.WrapWithDetails(err, "writing file",
				"path", dest)
		}

		_, _ = fmt.Fprintf(w, "  %s %s\n", action, dest)
	}

	if err := removeRetired(w, fw, baseDir); err != nil {
		return err
	}

	// Install hooks into ~/.claude/settings.json (always — hooks are global).
	_, _ = fmt.Fprintln(w, "\nInstalling Claude Code hooks...")
	if err := InstallHooks(w, fw); err != nil {
		return err
	}

	// Attribute the agent's host-run commits to the bot via the project
	// settings env, so authorship alone separates agent work from developer
	// work on the developer's own machine — the seam the container exec and
	// deployer rebase do not cover (SC-2854). Always the project file, even
	// under --personal, since the identity is per-project.
	_, _ = fmt.Fprintln(w, "\nSetting agent commit identity...")
	if err := InstallGitIdentity(w, fw); err != nil {
		return err
	}

	return nil
}
