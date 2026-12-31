package resources

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"
	transformationprojects "github.com/hevoio/hevo-go-sdk/transformation_projects"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// TransformationProject is the hevo_transformation_project resource.
func TransformationProject() resource.Resource {
	return &transformationProject{}
}

type transformationProject struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure   = (*transformationProject)(nil)
	_ resource.ResourceWithImportState = (*transformationProject)(nil)
	_ resource.ResourceWithModifyPlan  = (*transformationProject)(nil)
)

func (r *transformationProject) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_transformation_project"
}

func (r *transformationProject) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.TransformationProjectResourceSchema()
}

func (r *transformationProject) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Import a project by its numeric id; got %q.", req.ID))

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan warns when the plan replaces the project, and when a Git Clone replacement keeps the
// SSH key the old project holds until it is deleted.
func (r *transformationProject) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}

	changed := replacedBy(ctx, req, resp, path.Root("git_provider"), path.Root("repo_url"), path.Root("account_id"))
	if len(changed) == 0 {
		return
	}

	resp.Diagnostics.AddWarning("The Transformation project will be replaced",
		"A change to "+strings.Join(changed, ", ")+" creates a new project. The old project is deleted with its "+
			"environments, variables and jobs.")

	var plan, state model.TransformationProjectResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if plan.GitProvider.ValueString() == transformationprojects.GitProviderGitClone && plan.AccountID.Equal(state.AccountID) {
		resp.Diagnostics.AddWarning("The new project reuses the old project's SSH key",
			"An SSH key serves one project and stays with the old project until its deletion finishes, so creating "+
				"the new project with it fails. Give the new repository a new hevo_git_ssh_key, for example with "+
				"lifecycle { replace_triggered_by = [...] } on the key.")
	}
}

func (r *transformationProject) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan model.TransformationProjectResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	accountID := parseID(plan.AccountID, "account_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	call := r.GetClient().CreateTransformationProject().
		ProjectName(plan.Name.ValueString()).
		GitProvider(plan.GitProvider.ValueString()).
		RepoURL(plan.RepoURL.ValueString()).
		AccountID(accountID)
	if !plan.ProjectSubdirectory.IsNull() {
		call.ProjectSubdirectory(plan.ProjectSubdirectory.ValueString())
	}

	created, err := call.Do(ctx)
	current := created.Data

	if err != nil {
		// The project may exist although the request failed; recording it keeps it from being orphaned.
		var found bool

		if core.MayHaveBeenCreated(err) {
			recoveryCtx, cancel := core.RecoveryContext(ctx, err)
			defer cancel()

			current, found = core.FindCreatedTransformationProject(recoveryCtx, r.GetClient(), plan.Name.ValueString())
		}

		if !found {
			resp.Diagnostics.AddError("Unable to create the Transformation project", core.ErrorDetail(err))

			return
		}

		resp.Diagnostics.AddWarning("The Transformation project was created although the request failed",
			fmt.Sprintf("Creating the project returned %q, but project %d named %q exists, so Terraform now manages it.",
				err, current.ID, current.Name))
	}

	plan.ReadFromResponse(current)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

//nolint:dupl // the same read over a different call and type
func (r *transformationProject) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	readInto(ctx, req, resp, "Transformation project",
		func(m *model.TransformationProjectResourceModel) types.String { return m.ID },
		func(ctx context.Context, id int64) (transformationprojects.Project, error) {
			current, err := r.GetClient().GetTransformationProject().ProjectID(id).Do(ctx)

			return current.Data, err
		},
		(*model.TransformationProjectResourceModel).ReadFromResponse)
}

func (r *transformationProject) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan, state model.TransformationProjectResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	id := parseID(state.ID, "id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	call := r.GetClient().UpdateTransformationProject().ProjectID(id).ProjectName(plan.Name.ValueString())

	// The API keeps the subdirectory when it is left out, so removing it sends an empty one.
	switch {
	case !plan.ProjectSubdirectory.IsNull():
		call.ProjectSubdirectory(plan.ProjectSubdirectory.ValueString())
	case !state.ProjectSubdirectory.IsNull():
		call.ProjectSubdirectory("")
	}

	updated, err := call.Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update the Transformation project", core.ErrorDetail(err))

		return
	}

	plan.ReadFromResponse(updated.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes the project. Hevo answers at once and removes its jobs in the background; the
// project reads as not found, and its name is free, straight away.
func (r *transformationProject) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationProjectResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	id := parseID(state.ID, "id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.GetClient().DeleteTransformationProject().ProjectID(id).Do(ctx); err != nil && !hevo.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete the Transformation project", core.ErrorDetail(err))
	}
}
