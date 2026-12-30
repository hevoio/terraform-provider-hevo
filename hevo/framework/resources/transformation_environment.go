package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// TransformationEnvironment is the hevo_transformation_environment resource.
func TransformationEnvironment() resource.Resource {
	return &transformationEnvironment{}
}

type transformationEnvironment struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure      = (*transformationEnvironment)(nil)
	_ resource.ResourceWithImportState    = (*transformationEnvironment)(nil)
	_ resource.ResourceWithModifyPlan     = (*transformationEnvironment)(nil)
	_ resource.ResourceWithValidateConfig = (*transformationEnvironment)(nil)
)

func (r *transformationEnvironment) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_transformation_environment"
}

func (r *transformationEnvironment) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.TransformationEnvironmentResourceSchema()
}

func (r *transformationEnvironment) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, environmentID, ok := importIDParts(req.ID, "<project_id>:<environment_id>", &resp.Diagnostics)
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), environmentID)...)
}

// ModifyPlan warns when the plan replaces the environment.
func (r *transformationEnvironment) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}

	if changed := replacedBy(ctx, req, resp, path.Root("project_id")); len(changed) > 0 {
		resp.Diagnostics.AddWarning("The Transformation environment will be replaced",
			"A change to "+strings.Join(changed, ", ")+" creates a new environment. The old environment is deleted "+
				"first, and Hevo disables the jobs that run in it.")
	}
}

// ValidateConfig checks that custom_branch_name comes with use_custom_branch = true, and only then.
func (r *transformationEnvironment) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var useCustomBranch types.Bool

	var customBranchName types.String

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("use_custom_branch"), &useCustomBranch)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("custom_branch_name"), &customBranchName)...)

	if useCustomBranch.IsUnknown() || customBranchName.IsUnknown() {
		return
	}

	switch {
	case useCustomBranch.ValueBool() && customBranchName.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("custom_branch_name"), "Missing custom_branch_name",
			"Set custom_branch_name when use_custom_branch is true.")
	case !useCustomBranch.ValueBool() && !customBranchName.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("custom_branch_name"), "custom_branch_name without use_custom_branch",
			"custom_branch_name is used only with use_custom_branch = true. Set it, or remove custom_branch_name.")
	}
}

func (r *transformationEnvironment) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan model.TransformationEnvironmentResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	projectID := parseID(plan.ProjectID, "project_id", &resp.Diagnostics)
	destinationID := parseID(plan.DestinationID, "destination_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	call := r.GetClient().CreateTransformationEnvironment().
		ProjectID(projectID).
		Name(plan.Name.ValueString()).
		Type(plan.Type.ValueString()).
		DefaultSchema(plan.DefaultSchema.ValueString()).
		DestinationID(destinationID).
		UseCustomBranch(plan.UseCustomBranch.ValueBool())
	if !plan.CustomBranchName.IsNull() {
		call.CustomBranchName(plan.CustomBranchName.ValueString())
	}

	created, err := call.Do(ctx)
	current := created.Data

	if err != nil {
		var found bool

		if core.MayHaveBeenCreated(err) {
			recoveryCtx, cancel := core.RecoveryContext(ctx, err)
			defer cancel()

			current, found = core.FindCreatedTransformationEnvironment(recoveryCtx, r.GetClient(), projectID, plan.Name.ValueString())
		}

		if !found {
			resp.Diagnostics.AddError("Unable to create the Transformation environment", core.ErrorDetail(err))

			return
		}

		resp.Diagnostics.AddWarning("The Transformation environment was created although the request failed",
			fmt.Sprintf("Creating the environment returned %q, but environment %d named %q exists, so Terraform now "+
				"manages it.", err, current.ID, current.Name))
	}

	plan.ReadFromResponse(current)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *transformationEnvironment) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationEnvironmentResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	projectID := parseID(state.ProjectID, "project_id", &resp.Diagnostics)
	id := parseID(state.ID, "id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.GetClient().GetTransformationEnvironment().ProjectID(projectID).EnvironmentID(id).Do(ctx)
	if hevo.IsNotFound(err) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to read the Transformation environment", core.ErrorDetail(err))

		return
	}

	state.ReadFromResponse(current.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces the environment's settings: the API takes the whole environment on every update.
func (r *transformationEnvironment) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan, state model.TransformationEnvironmentResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	projectID := parseID(state.ProjectID, "project_id", &resp.Diagnostics)
	id := parseID(state.ID, "id", &resp.Diagnostics)
	destinationID := parseID(plan.DestinationID, "destination_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	call := r.GetClient().UpdateTransformationEnvironment().
		ProjectID(projectID).
		EnvironmentID(id).
		Name(plan.Name.ValueString()).
		Type(plan.Type.ValueString()).
		DefaultSchema(plan.DefaultSchema.ValueString()).
		DestinationID(destinationID).
		UseCustomBranch(plan.UseCustomBranch.ValueBool())
	if !plan.CustomBranchName.IsNull() {
		call.CustomBranchName(plan.CustomBranchName.ValueString())
	}

	updated, err := call.Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update the Transformation environment", core.ErrorDetail(err))

		return
	}

	plan.ReadFromResponse(updated.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes the environment at once. Hevo disables the active jobs that use it.
func (r *transformationEnvironment) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationEnvironmentResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	projectID := parseID(state.ProjectID, "project_id", &resp.Diagnostics)
	id := parseID(state.ID, "id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.GetClient().DeleteTransformationEnvironment().ProjectID(projectID).EnvironmentID(id).Do(ctx)
	if err != nil && !hevo.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete the Transformation environment", core.ErrorDetail(err))
	}
}
