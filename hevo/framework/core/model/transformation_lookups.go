package model

import (
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk/git"
	transformationenvironments "github.com/hevoio/hevo-go-sdk/transformation_environments"
	transformationjobs "github.com/hevoio/hevo-go-sdk/transformation_jobs"
	transformationprojects "github.com/hevoio/hevo-go-sdk/transformation_projects"
	transformationruns "github.com/hevoio/hevo-go-sdk/transformation_runs"
)

// GitAccountModel is one Git account.
type GitAccountModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	AccountType types.String `tfsdk:"account_type"`
	GitProvider types.String `tfsdk:"git_provider"`
}

// NewGitAccount maps one API Git account.
func NewGitAccount(a git.GitAccount) GitAccountModel {
	return GitAccountModel{
		ID:          idValue(a.ID),
		Name:        types.StringValue(a.Name),
		AccountType: types.StringValue(a.AccountType),
		GitProvider: types.StringValue(a.GitProvider),
	}
}

// GitAccountsDatasourceModel is the Terraform value of the hevo_git_accounts data source.
type GitAccountsDatasourceModel struct {
	Accounts []GitAccountModel `tfsdk:"accounts"`
}

// TransformationProjectModel is a project as the data sources expose it.
type TransformationProjectModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	GitProvider         types.String `tfsdk:"git_provider"`
	RepoURL             types.String `tfsdk:"repo_url"`
	RepoName            types.String `tfsdk:"repo_name"`
	AccountID           types.String `tfsdk:"account_id"`
	ProjectSubdirectory types.String `tfsdk:"project_subdirectory"`
	CreatedAt           types.String `tfsdk:"created_at"`
	CreatedBy           types.String `tfsdk:"created_by"`
}

// NewTransformationProject maps one API project.
func NewTransformationProject(p transformationprojects.Project) TransformationProjectModel {
	return TransformationProjectModel{
		ID:                  idValue(p.ID),
		Name:                types.StringValue(p.Name),
		GitProvider:         types.StringValue(p.GitProvider),
		RepoURL:             types.StringValue(p.RepoURL),
		RepoName:            types.StringValue(p.RepoName),
		AccountID:           idValue(p.GitAccountID),
		ProjectSubdirectory: optionalString(p.ProjectSubdirectory),
		CreatedAt:           millisToRFC3339(p.CreatedAt),
		CreatedBy:           idValue(p.CreatedBy),
	}
}

// TransformationProjectsDatasourceModel is the Terraform value of the hevo_transformation_projects
// data source.
type TransformationProjectsDatasourceModel struct {
	Projects []TransformationProjectModel `tfsdk:"projects"`
}

// TransformationEnvironmentModel is an environment as the list data source exposes it.
type TransformationEnvironmentModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Type             types.String `tfsdk:"type"`
	DefaultSchema    types.String `tfsdk:"default_schema"`
	DestinationID    types.String `tfsdk:"destination_id"`
	UseCustomBranch  types.Bool   `tfsdk:"use_custom_branch"`
	CustomBranchName types.String `tfsdk:"custom_branch_name"`
	CreatedAt        types.String `tfsdk:"created_at"`
	CreatedBy        types.String `tfsdk:"created_by"`
}

// NewTransformationEnvironment maps one API environment.
func NewTransformationEnvironment(e transformationenvironments.Environment) TransformationEnvironmentModel {
	return TransformationEnvironmentModel{
		ID:               idValue(e.ID),
		Name:             types.StringValue(e.Name),
		Type:             types.StringValue(e.Type),
		DefaultSchema:    types.StringValue(e.DefaultSchema),
		DestinationID:    idValue(e.DestinationID),
		UseCustomBranch:  types.BoolValue(e.UseCustomBranch),
		CustomBranchName: optionalString(e.CustomBranchName),
		CreatedAt:        millisToRFC3339(e.CreatedAt),
		CreatedBy:        idValue(e.CreatedBy),
	}
}

// TransformationEnvironmentDatasourceModel is the Terraform value of the
// hevo_transformation_environment data source.
type TransformationEnvironmentDatasourceModel struct {
	TransformationEnvironmentModel

	ProjectID types.String `tfsdk:"project_id"`
}

// TransformationEnvironmentsDatasourceModel is the Terraform value of the
// hevo_transformation_environments data source.
type TransformationEnvironmentsDatasourceModel struct {
	ProjectID    types.String                     `tfsdk:"project_id"`
	Environments []TransformationEnvironmentModel `tfsdk:"environments"`
}

// VariableValuesModel are a variable's values as Hevo returns them, secrets masked.
type VariableValuesModel struct {
	ProjectDefaultValue types.String `tfsdk:"project_default_value"`
	EnvironmentValues   types.Map    `tfsdk:"environment_values"`
}

// NewVariableValues maps one API variable's values.
func NewVariableValues(v transformationenvironments.Variable) VariableValuesModel {
	values := VariableValuesModel{
		ProjectDefaultValue: types.StringNull(),
		EnvironmentValues:   types.MapNull(types.StringType),
	}

	if v.ProjectDefaultValue != nil {
		values.ProjectDefaultValue = types.StringValue(*v.ProjectDefaultValue)
	}

	if len(v.EnvironmentValues) > 0 {
		elements := map[string]attr.Value{}
		for _, ev := range v.EnvironmentValues {
			elements[strconv.FormatInt(ev.EnvironmentID, 10)] = types.StringValue(ev.Value)
		}

		values.EnvironmentValues = types.MapValueMust(types.StringType, elements)
	}

	return values
}

// TransformationVariableModel is one row of the variables table.
type TransformationVariableModel struct {
	VariableValuesModel

	Key types.String `tfsdk:"key"`
}

// TransformationVariableHeaderModel names an environment column of the variables table.
type TransformationVariableHeaderModel struct {
	EnvironmentID   types.String `tfsdk:"environment_id"`
	EnvironmentName types.String `tfsdk:"environment_name"`
}

// TransformationEnvironmentVariablesDatasourceModel is the Terraform value of the
// hevo_transformation_environment_variables data source.
type TransformationEnvironmentVariablesDatasourceModel struct {
	ProjectID    types.String                        `tfsdk:"project_id"`
	Environments []TransformationVariableHeaderModel `tfsdk:"environments"`
	Variables    []TransformationVariableModel       `tfsdk:"variables"`
}

// TransformationEnvironmentVariableDatasourceModel is the Terraform value of the
// hevo_transformation_environment_variable data source.
type TransformationEnvironmentVariableDatasourceModel struct {
	VariableValuesModel

	ProjectID types.String `tfsdk:"project_id"`
	Key       types.String `tfsdk:"key"`
}

// TransformationJobSummaryModel is the part of a job both job data sources expose.
type TransformationJobSummaryModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	JobType       types.String `tfsdk:"job_type"`
	Trigger       types.String `tfsdk:"trigger"`
	Status        types.String `tfsdk:"status"`
	StatusReason  types.String `tfsdk:"status_reason"`
	ProjectID     types.String `tfsdk:"project_id"`
	EnvironmentID types.String `tfsdk:"environment_id"`
	CreatedAt     types.String `tfsdk:"created_at"`
	CreatedBy     types.String `tfsdk:"created_by"`
}

// NewTransformationJobSummary maps the shared part of one API job.
func NewTransformationJobSummary(j transformationjobs.Job) TransformationJobSummaryModel {
	return TransformationJobSummaryModel{
		ID:            idValue(j.ID),
		Name:          types.StringValue(j.JobName),
		JobType:       types.StringValue(j.JobType),
		Trigger:       types.StringValue(j.Trigger),
		Status:        types.StringValue(j.Status),
		StatusReason:  optionalString(j.StatusReason),
		ProjectID:     idValue(j.ProjectID),
		EnvironmentID: idValue(j.EnvironmentID),
		CreatedAt:     millisToRFC3339(j.CreatedAt),
		CreatedBy:     idValue(j.CreatedBy),
	}
}

// TransformationJobDatasourceModel is the Terraform value of the hevo_transformation_job data source.
type TransformationJobDatasourceModel struct {
	TransformationJobSummaryModel

	DbtCommands           types.List                   `tfsdk:"dbt_commands"`
	Schedule              *TransformationScheduleModel `tfsdk:"schedule"`
	IntegrationIDs        types.List                   `tfsdk:"integration_ids"`
	DeferralEnvironmentID types.String                 `tfsdk:"deferral_environment_id"`
	RunSourceFreshness    types.Bool                   `tfsdk:"run_source_freshness"`
	GenerateDocsOnRun     types.Bool                   `tfsdk:"generate_docs_on_run"`
}

// NewTransformationJobDatasource maps one job's details, through the resource's mapping.
func NewTransformationJobDatasource(j transformationjobs.Job) TransformationJobDatasourceModel {
	var r TransformationJobResourceModel

	r.ReadFromResponse(j)

	return TransformationJobDatasourceModel{
		TransformationJobSummaryModel: NewTransformationJobSummary(j),
		DbtCommands:                   r.DbtCommands,
		Schedule:                      r.Schedule,
		IntegrationIDs:                r.IntegrationIDs,
		DeferralEnvironmentID:         r.DeferralEnvironmentID,
		RunSourceFreshness:            r.RunSourceFreshness,
		GenerateDocsOnRun:             r.GenerateDocsOnRun,
	}
}

// TransformationJobListModel is a job as the list data source exposes it.
type TransformationJobListModel struct {
	TransformationJobSummaryModel

	LastRunAt     types.String `tfsdk:"last_run_at"`
	LastRunStatus types.String `tfsdk:"last_run_status"`
	NextRunAt     types.String `tfsdk:"next_run_at"`
}

// NewTransformationJobListItem maps one job of a list page.
func NewTransformationJobListItem(j transformationjobs.Job) TransformationJobListModel {
	return TransformationJobListModel{
		TransformationJobSummaryModel: NewTransformationJobSummary(j),
		LastRunAt:                     optionalMillis(j.LastRunAt),
		LastRunStatus:                 optionalString(j.LastRunStatus),
		NextRunAt:                     optionalMillis(j.NextRunAt),
	}
}

// TransformationJobsDatasourceModel is the Terraform value of the hevo_transformation_jobs data source.
type TransformationJobsDatasourceModel struct {
	ProjectID types.String                 `tfsdk:"project_id"`
	JobTypes  []types.String               `tfsdk:"job_types"`
	Statuses  []types.String               `tfsdk:"statuses"`
	Jobs      []TransformationJobListModel `tfsdk:"jobs"`
}

// TransformationRunModel is one run of a job.
type TransformationRunModel struct {
	ID            types.String `tfsdk:"id"`
	Trigger       types.String `tfsdk:"trigger"`
	Status        types.String `tfsdk:"status"`
	StatusReason  types.String `tfsdk:"status_reason"`
	ParentRunID   types.String `tfsdk:"parent_run_id"`
	SourceBranch  types.String `tfsdk:"source_branch"`
	CommitID      types.String `tfsdk:"commit_id"`
	PullRequestID types.String `tfsdk:"pull_request_id"`
	CreatedAt     types.String `tfsdk:"created_at"`
	EndedAt       types.String `tfsdk:"ended_at"`
}

// NewTransformationRun maps one API run.
func NewTransformationRun(r transformationruns.Run) TransformationRunModel {
	run := TransformationRunModel{
		ID:            types.StringValue(r.ID),
		Trigger:       types.StringValue(r.Trigger),
		Status:        types.StringValue(r.Status),
		StatusReason:  optionalString(r.StatusReason),
		ParentRunID:   optionalString(r.ParentRunID),
		SourceBranch:  types.StringNull(),
		CommitID:      types.StringNull(),
		PullRequestID: types.StringNull(),
		CreatedAt:     millisToRFC3339(r.CreatedAt),
		EndedAt:       optionalMillis(r.EndedAt),
	}

	if g := r.GitDetails; g != nil {
		run.SourceBranch = optionalString(g.SourceBranch)
		run.CommitID = optionalString(g.CommitID)
		run.PullRequestID = optionalID(g.PullRequestID)
	}

	return run
}

// TransformationJobRunsDatasourceModel is the Terraform value of the hevo_transformation_job_runs
// data source.
type TransformationJobRunsDatasourceModel struct {
	JobID     types.String             `tfsdk:"job_id"`
	Statuses  []types.String           `tfsdk:"statuses"`
	Triggers  []types.String           `tfsdk:"triggers"`
	GitBranch types.String             `tfsdk:"git_branch"`
	Limit     types.Int64              `tfsdk:"limit"`
	Runs      []TransformationRunModel `tfsdk:"runs"`
}

func optionalMillis(ms *int64) types.String {
	if ms == nil {
		return types.StringNull()
	}

	return millisToRFC3339(*ms)
}

// IDValue is a sequence id as Terraform holds ids: a string, or null for none.
func IDValue(id int64) types.String { return idValue(id) }

// StringValue is a string attribute value.
func StringValue(s string) types.String { return types.StringValue(s) }
