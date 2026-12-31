package resources

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"
	transformationjobs "github.com/hevoio/hevo-go-sdk/transformation_jobs"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// TransformationJobState is the hevo_transformation_job_state resource.
func TransformationJobState() resource.Resource {
	return &transformationJobState{}
}

type transformationJobState struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure   = (*transformationJobState)(nil)
	_ resource.ResourceWithImportState = (*transformationJobState)(nil)
)

func (r *transformationJobState) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_transformation_job_state"
}

func (r *transformationJobState) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.TransformationJobStateResourceSchema(ctx)
}

func (r *transformationJobState) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var diags diag.Diagnostics

	parseID(types.StringValue(req.ID), "job_id", &diags)

	if diags.HasError() {
		resp.Diagnostics.AddError("Invalid import id", "Import by the job's numeric id; got \""+req.ID+"\".")

		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("job_id"), req.ID)...)
}

func (r *transformationJobState) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model.TransformationJobStateResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	timeout, diags := plan.Timeouts.Create(ctx, defaultTransformationJobTimeout)
	resp.Diagnostics.Append(diags...)

	r.apply(ctx, timeout, plan, &resp.State, &resp.Diagnostics)
}

func (r *transformationJobState) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan model.TransformationJobStateResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	timeout, diags := plan.Timeouts.Update(ctx, defaultTransformationJobTimeout)
	resp.Diagnostics.Append(diags...)

	r.apply(ctx, timeout, plan, &resp.State, &resp.Diagnostics)
}

// apply enables or disables the job unless it already is so, retrying while it is busy, waits for
// it to settle, and records it.
func (r *transformationJobState) apply(
	ctx context.Context,
	timeout time.Duration,
	plan model.TransformationJobStateResourceModel,
	state *tfsdk.State,
	diags *diag.Diagnostics,
) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(diags)

		return
	}

	id := parseID(plan.JobID, "job_id", diags)

	if diags.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Let a create or edit still being applied finish. A FAILED job can be enabled, so its error is
	// not fatal here.
	current, err := core.WaitForTransformationJob(ctx, r.GetClient(), id)
	if err != nil && current.Status != transformationjobs.JobStatusFailed {
		diags.AddError("Unable to read the Transformation job", core.ErrorDetail(err))

		return
	}

	paused := plan.Paused.ValueBool()
	running := current.Status != transformationjobs.JobStatusDisabled && current.Status != transformationjobs.JobStatusFailed

	if running == paused {
		action, send := "enable", func(ctx context.Context) error {
			_, err := r.GetClient().EnableTransformationJob().JobID(id).Do(ctx)

			return err
		}

		if paused {
			action, send = "disable", func(ctx context.Context) error {
				_, err := r.GetClient().DisableTransformationJob().JobID(id).Do(ctx)

				return err
			}
		}

		if err := core.RetryOnConflict(ctx, send); err != nil {
			diags.AddError("Unable to "+action+" the Transformation job", core.ErrorDetail(err))

			return
		}

		if _, err := core.WaitForTransformationJob(ctx, r.GetClient(), id); err != nil {
			diags.AddError("The Transformation job did not finish trying to "+action, core.ErrorDetail(err))

			return
		}
	}

	plan.ID = plan.JobID
	diags.Append(state.Set(ctx, &plan)...)
}

func (r *transformationJobState) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationJobStateResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	id := parseID(state.JobID, "job_id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.GetClient().GetTransformationJob().JobID(id).Do(ctx)
	if hevo.IsNotFound(err) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to read the Transformation job", core.ErrorDetail(err))

		return
	}

	// A job being disabled counts as paused, one being enabled as not. A FAILED job's trigger isn't
	// running either, so paused = false shows as a change that enables it again.
	switch current.Data.Status {
	case transformationjobs.JobStatusDisabled, transformationjobs.JobStatusDisabling, transformationjobs.JobStatusFailed:
		state.Paused = types.BoolValue(true)
	default:
		state.Paused = types.BoolValue(false)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the job enabled or paused as it is.
func (r *transformationJobState) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}
