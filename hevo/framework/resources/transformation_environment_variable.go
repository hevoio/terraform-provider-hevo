package resources

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// TransformationEnvironmentVariable is the hevo_transformation_environment_variable resource.
func TransformationEnvironmentVariable() resource.Resource {
	return &transformationEnvironmentVariable{}
}

type transformationEnvironmentVariable struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure      = (*transformationEnvironmentVariable)(nil)
	_ resource.ResourceWithImportState    = (*transformationEnvironmentVariable)(nil)
	_ resource.ResourceWithModifyPlan     = (*transformationEnvironmentVariable)(nil)
	_ resource.ResourceWithValidateConfig = (*transformationEnvironmentVariable)(nil)
)

func (r *transformationEnvironmentVariable) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_transformation_environment_variable"
}

func (r *transformationEnvironmentVariable) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.TransformationEnvironmentVariableResourceSchema()
}

func (r *transformationEnvironmentVariable) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	projectID, key, ok := importIDParts(req.ID, "<project_id>:<key>", &resp.Diagnostics)
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("key"), key)...)
}

// ModifyPlan warns when the plan replaces the variable.
func (r *transformationEnvironmentVariable) ModifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}

	if changed := replacedBy(ctx, req, resp, path.Root("project_id"), path.Root("key")); len(changed) > 0 {
		resp.Diagnostics.AddWarning("The Transformation environment variable will be replaced",
			"A change to "+strings.Join(changed, ", ")+" creates a new variable. The old variable is deleted first, "+
				"so jobs that run before the apply finishes don't see it.")
	}
}

// ValidateConfig checks that the variable has a value: the API needs a project default or an
// environment value.
func (r *transformationEnvironmentVariable) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var defaultValue types.String

	var environmentValues types.Map

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_default_value"), &defaultValue)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("environment_values"), &environmentValues)...)

	if defaultValue.IsUnknown() || environmentValues.IsUnknown() {
		return
	}

	if defaultValue.IsNull() && len(environmentValues.Elements()) == 0 {
		resp.Diagnostics.AddError("The variable has no value",
			"Set project_default_value, environment_values, or both.")
	}
}

// variableValues are the value setters the variable's create and update calls share.
type variableValues[S any] interface {
	ProjectDefaultValue(value string) S
	EnvironmentValue(environmentID int64, value string) S
}

// withValues sets the planned values on a create or update call, environments in id order.
func withValues[S variableValues[S]](call S, plan model.TransformationEnvironmentVariableResourceModel, diags *diag.Diagnostics) S {
	if !plan.ProjectDefaultValue.IsNull() {
		call.ProjectDefaultValue(plan.ProjectDefaultValue.ValueString())
	}

	elements := plan.EnvironmentValues.Elements()

	keys := make([]string, 0, len(elements))
	for k := range elements {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		id := parseID(types.StringValue(k), "environment_values", diags)
		if value, ok := elements[k].(types.String); ok {
			call.EnvironmentValue(id, value.ValueString())
		}
	}

	return call
}

// findCreated reports whether a create that failed with err still made the variable.
func (r *transformationEnvironmentVariable) findCreated(ctx context.Context, err error, projectID int64, key string) bool {
	recoveryCtx, cancel := core.RecoveryContext(ctx, err)
	defer cancel()

	return core.FindCreatedTransformationVariable(recoveryCtx, r.GetClient(), projectID, key)
}

// send creates or replaces the variable with the planned values.
func (r *transformationEnvironmentVariable) send(
	ctx context.Context,
	plan model.TransformationEnvironmentVariableResourceModel,
	create bool,
	diags *diag.Diagnostics,
) (model.TransformationEnvironmentVariableResourceModel, bool) {
	projectID := parseID(plan.ProjectID, "project_id", diags)
	key := plan.Key.ValueString()

	var do func(context.Context) error

	if create {
		call := withValues(r.GetClient().CreateTransformationVariable().ProjectID(projectID).Key(key), plan, diags)
		do = func(ctx context.Context) error { _, err := call.Do(ctx); return err }
	} else {
		call := withValues(r.GetClient().UpdateTransformationVariable().ProjectID(projectID).Key(key), plan, diags)
		do = func(ctx context.Context) error { _, err := call.Do(ctx); return err }
	}

	if diags.HasError() {
		return plan, false
	}

	switch err := do(ctx); {
	case err == nil:
	case create && core.MayHaveBeenCreated(err) && r.findCreated(ctx, err, projectID, key):
		diags.AddWarning("The variable was created although the request failed",
			fmt.Sprintf("Creating the variable returned %q, but project %d has %s, so Terraform now manages it.",
				err, projectID, key))
	case create && hevo.IsConflict(err):
		diags.AddError("The variable already exists",
			fmt.Sprintf("Project %d already has %s. Import it with `terraform import <address> %d:%s`.\n\n%s",
				projectID, key, projectID, key, core.ErrorDetail(err)))

		return plan, false
	default:
		diags.AddError("Unable to save the variable", core.ErrorDetail(err))

		return plan, false
	}

	// The response masks secrets, so state keeps the planned values.
	plan.ID = types.StringValue(plan.ProjectID.ValueString() + ":" + key)

	return plan, true
}

func (r *transformationEnvironmentVariable) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.save(ctx, req.Plan, &resp.State, &resp.Diagnostics, true)
}

func (r *transformationEnvironmentVariable) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationEnvironmentVariableResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	projectID := parseID(state.ProjectID, "project_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.GetClient().GetTransformationVariable().ProjectID(projectID).Key(state.Key.ValueString()).Do(ctx)
	if hevo.IsNotFound(err) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to read the variable", core.ErrorDetail(err))

		return
	}

	if state.ReadFromResponse(current.Data) {
		resp.Diagnostics.AddWarning("Secret values are not in state",
			"Hevo masks the values of "+state.Key.ValueString()+", so they could not be read. Set them in the "+
				"configuration; the next apply sends them.")
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces all of the variable's values: a value removed from the configuration is deleted.
func (r *transformationEnvironmentVariable) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.save(ctx, req.Plan, &resp.State, &resp.Diagnostics, false)
}

// save creates or replaces the variable from the plan and records it.
func (r *transformationEnvironmentVariable) save(
	ctx context.Context,
	planned tfsdk.Plan,
	state *tfsdk.State,
	diags *diag.Diagnostics,
	create bool,
) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(diags)

		return
	}

	var plan model.TransformationEnvironmentVariableResourceModel

	diags.Append(planned.Get(ctx, &plan)...)

	if diags.HasError() {
		return
	}

	if saved, ok := r.send(ctx, plan, create, diags); ok {
		diags.Append(state.Set(ctx, &saved)...)
	}
}

func (r *transformationEnvironmentVariable) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationEnvironmentVariableResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	projectID := parseID(state.ProjectID, "project_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.GetClient().DeleteTransformationVariable().ProjectID(projectID).Key(state.Key.ValueString()).Do(ctx)
	if err != nil && !hevo.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete the variable", core.ErrorDetail(err))
	}
}
