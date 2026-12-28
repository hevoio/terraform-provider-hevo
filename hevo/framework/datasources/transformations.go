package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hevoio/hevo-go-sdk"
	"github.com/hevoio/hevo-go-sdk/common"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// GitAccounts is the hevo_git_accounts data source.
func GitAccounts() datasource.DataSource {
	return &lookup{typeName: "git_accounts", schema: hevoschema.GitAccountsDatasourceSchema, read: readGitAccounts}
}

// TransformationProject is the hevo_transformation_project data source.
func TransformationProject() datasource.DataSource {
	return &lookup{
		typeName: "transformation_project", schema: hevoschema.TransformationProjectDatasourceSchema,
		read: readTransformationProject,
	}
}

// TransformationProjects is the hevo_transformation_projects data source.
func TransformationProjects() datasource.DataSource {
	return &lookup{
		typeName: "transformation_projects", schema: hevoschema.TransformationProjectsDatasourceSchema,
		read: readTransformationProjects,
	}
}

// TransformationEnvironment is the hevo_transformation_environment data source.
func TransformationEnvironment() datasource.DataSource {
	return &lookup{
		typeName: "transformation_environment", schema: hevoschema.TransformationEnvironmentDatasourceSchema,
		read: readTransformationEnvironment,
	}
}

// TransformationEnvironments is the hevo_transformation_environments data source.
func TransformationEnvironments() datasource.DataSource {
	return &lookup{
		typeName: "transformation_environments", schema: hevoschema.TransformationEnvironmentsDatasourceSchema,
		read: readTransformationEnvironments,
	}
}

// TransformationEnvironmentVariables is the hevo_transformation_environment_variables data source.
func TransformationEnvironmentVariables() datasource.DataSource {
	return &lookup{
		typeName: "transformation_environment_variables", schema: hevoschema.TransformationEnvironmentVariablesDatasourceSchema,
		read: readTransformationEnvironmentVariables,
	}
}

// TransformationEnvironmentVariable is the hevo_transformation_environment_variable data source.
func TransformationEnvironmentVariable() datasource.DataSource {
	return &lookup{
		typeName: "transformation_environment_variable", schema: hevoschema.TransformationEnvironmentVariableDatasourceSchema,
		read: readTransformationEnvironmentVariable,
	}
}

// TransformationJob is the hevo_transformation_job data source.
func TransformationJob() datasource.DataSource {
	return &lookup{
		typeName: "transformation_job", schema: hevoschema.TransformationJobDatasourceSchema, read: readTransformationJob,
	}
}

// TransformationJobs is the hevo_transformation_jobs data source.
func TransformationJobs() datasource.DataSource {
	return &lookup{
		typeName: "transformation_jobs", schema: hevoschema.TransformationJobsDatasourceSchema, read: readTransformationJobs,
	}
}

// TransformationJobRuns is the hevo_transformation_job_runs data source.
func TransformationJobRuns() datasource.DataSource {
	return &lookup{
		typeName: "transformation_job_runs", schema: hevoschema.TransformationJobRunsDatasourceSchema,
		read: readTransformationJobRuns,
	}
}

// listAll reads every page of a list, keeping the same page size throughout: the Transformation
// API refuses a cursor sent with a different limit.
func listAll[T any](ctx context.Context, page func(context.Context, *string) ([]T, common.ListResponse, error)) ([]T, error) {
	items := []T{}

	var cursor *string

	for {
		data, list, err := page(ctx, cursor)
		if err != nil {
			return nil, err
		}

		items = append(items, data...)

		if !list.HasMore || list.NextCursor == "" {
			return items, nil
		}

		cursor = &list.NextCursor
	}
}

//nolint:dupl // the same read over a different call and type
func readGitAccounts(ctx context.Context, client *hevo.Client, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	accounts, err := listAll(ctx, func(ctx context.Context, cursor *string) ([]model.GitAccountModel, common.ListResponse, error) {
		call := client.ListGitAccounts().Limit(pageLimit)
		if cursor != nil {
			call.Cursor(*cursor)
		}

		page, err := call.Do(ctx)

		return mapAll(page.Data, model.NewGitAccount), page.ListResponse, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Git accounts", core.ErrorDetail(err))

		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model.GitAccountsDatasourceModel{Accounts: accounts})...)
}

//nolint:dupl // the same read over a different call and type
func readTransformationProject(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationProjectModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	id, ok := parseID(data.ID.ValueString(), "id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	found, err := client.GetTransformationProject().ProjectID(id).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the Transformation project", core.ErrorDetail(err))

		return
	}

	data = model.NewTransformationProject(found.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

//nolint:dupl // the same read over a different call and type
func readTransformationProjects(ctx context.Context, client *hevo.Client, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	projects, err := listAll(ctx, func(ctx context.Context, cursor *string) ([]model.TransformationProjectModel, common.ListResponse, error) {
		call := client.ListTransformationProjects().Limit(pageLimit)
		if cursor != nil {
			call.Cursor(*cursor)
		}

		page, err := call.Do(ctx)

		return mapAll(page.Data, model.NewTransformationProject), page.ListResponse, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Transformation projects", core.ErrorDetail(err))

		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model.TransformationProjectsDatasourceModel{Projects: projects})...)
}

func readTransformationEnvironment(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationEnvironmentDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	projectID, ok := parseID(data.ProjectID.ValueString(), "project_id", &resp.Diagnostics)
	id, idOK := parseID(data.ID.ValueString(), "id", &resp.Diagnostics)

	if !ok || !idOK || resp.Diagnostics.HasError() {
		return
	}

	found, err := client.GetTransformationEnvironment().ProjectID(projectID).EnvironmentID(id).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the Transformation environment", core.ErrorDetail(err))

		return
	}

	data.TransformationEnvironmentModel = model.NewTransformationEnvironment(found.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func readTransformationEnvironments(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationEnvironmentsDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	projectID, ok := parseID(data.ProjectID.ValueString(), "project_id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	environments, err := listAll(ctx, func(ctx context.Context, cursor *string) ([]model.TransformationEnvironmentModel, common.ListResponse, error) {
		call := client.ListTransformationEnvironments().ProjectID(projectID).Limit(pageLimit)
		if cursor != nil {
			call.Cursor(*cursor)
		}

		page, err := call.Do(ctx)

		return mapAll(page.Data, model.NewTransformationEnvironment), page.ListResponse, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Transformation environments", core.ErrorDetail(err))

		return
	}

	data.Environments = environments
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func readTransformationEnvironmentVariables(
	ctx context.Context,
	client *hevo.Client,
	req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var data model.TransformationEnvironmentVariablesDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	projectID, ok := parseID(data.ProjectID.ValueString(), "project_id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	found, err := client.GetTransformationVariables().ProjectID(projectID).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the variables", core.ErrorDetail(err))

		return
	}

	data.Environments = []model.TransformationVariableHeaderModel{}
	for _, e := range found.Data.Environments {
		data.Environments = append(data.Environments, model.TransformationVariableHeaderModel{
			EnvironmentID: model.IDValue(e.EnvironmentID), EnvironmentName: model.StringValue(e.EnvironmentName),
		})
	}

	data.Variables = []model.TransformationVariableModel{}
	for _, v := range found.Data.Variables {
		data.Variables = append(data.Variables, model.TransformationVariableModel{
			VariableValuesModel: model.NewVariableValues(v), Key: model.StringValue(v.Key),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func readTransformationEnvironmentVariable(
	ctx context.Context,
	client *hevo.Client,
	req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var data model.TransformationEnvironmentVariableDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	projectID, ok := parseID(data.ProjectID.ValueString(), "project_id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	found, err := client.GetTransformationVariable().ProjectID(projectID).Key(data.Key.ValueString()).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the variable", core.ErrorDetail(err))

		return
	}

	data.VariableValuesModel = model.NewVariableValues(found.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

//nolint:dupl // the same read over a different call and type
func readTransformationJob(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationJobDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	id, ok := parseID(data.ID.ValueString(), "id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	found, err := client.GetTransformationJob().JobID(id).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the Transformation job", core.ErrorDetail(err))

		return
	}

	data = model.NewTransformationJobDatasource(found.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func readTransformationJobs(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationJobsDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	projectID, ok := parseID(data.ProjectID.ValueString(), "project_id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	jobTypes, statuses := stringValues(data.JobTypes), stringValues(data.Statuses)

	jobs, err := listAll(ctx, func(ctx context.Context, cursor *string) ([]model.TransformationJobListModel, common.ListResponse, error) {
		call := client.ListTransformationJobs().ProjectID(projectID).Limit(pageLimit).JobTypes(jobTypes...).Statuses(statuses...)
		if cursor != nil {
			call.Cursor(*cursor)
		}

		page, err := call.Do(ctx)

		return mapAll(page.Data, model.NewTransformationJobListItem), page.ListResponse, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Transformation jobs", core.ErrorDetail(err))

		return
	}

	data.Jobs = jobs
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func readTransformationJobRuns(ctx context.Context, client *hevo.Client, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data model.TransformationJobRunsDatasourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	jobID, ok := parseID(data.JobID.ValueString(), "job_id", &resp.Diagnostics)
	if !ok || resp.Diagnostics.HasError() {
		return
	}

	limit := defaultJobsLimit
	if !data.Limit.IsNull() {
		limit = int(data.Limit.ValueInt64())
	}

	// One page size throughout: the API refuses a cursor sent with a different limit.
	pageSize := min(limit, pageLimit)
	data.Runs = []model.TransformationRunModel{}

	var cursor *string

	for len(data.Runs) < limit {
		call := client.ListTransformationJobRuns().JobID(jobID).Limit(pageSize).
			Statuses(stringValues(data.Statuses)...).Triggers(stringValues(data.Triggers)...)
		if !data.GitBranch.IsNull() {
			call.GitBranch(data.GitBranch.ValueString())
		}

		if cursor != nil {
			call.Cursor(*cursor)
		}

		page, err := call.Do(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Unable to list the job's runs", core.ErrorDetail(err))

			return
		}

		for _, r := range page.Data {
			if len(data.Runs) < limit {
				data.Runs = append(data.Runs, model.NewTransformationRun(r))
			}
		}

		if !page.HasMore || page.NextCursor == "" {
			break
		}

		cursor = &page.NextCursor
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapAll[A, B any](items []A, mapOne func(A) B) []B {
	out := make([]B, 0, len(items))
	for _, item := range items {
		out = append(out, mapOne(item))
	}

	return out
}
