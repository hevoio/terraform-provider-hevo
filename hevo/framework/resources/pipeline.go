package resources

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"
	"github.com/hevoio/hevo-go-sdk/pipelines"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

const defaultPipelineTimeout = 20 * time.Minute

// Pipeline is the hevo_pipeline resource.
func Pipeline() resource.Resource {
	return &pipeline{}
}

type pipeline struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure      = (*pipeline)(nil)
	_ resource.ResourceWithImportState    = (*pipeline)(nil)
	_ resource.ResourceWithModifyPlan     = (*pipeline)(nil)
	_ resource.ResourceWithValidateConfig = (*pipeline)(nil)
)

func (r *pipeline) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pipeline"
}

func (r *pipeline) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.PipelineResourceSchema(ctx)
}

func (r *pipeline) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Import a Pipeline by its numeric id; got %q.", req.ID))

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ValidateConfig checks the schedule and the failure handling policy as Hevo does, with Hevo's
// messages.
func (r *pipeline) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	validateSchedule(ctx, req, resp)
	validateFailureHandlingPolicy(ctx, req, resp)
	validateLatencyAlert(ctx, req, resp)
}

// validateLatencyAlert checks an enabled alert's threshold: from 5 minutes to 15 days, and at least
// twice a SCHEDULED Pipeline's frequency. A threshold not set is left to Hevo.
func validateLatencyAlert(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	alert := path.Root("latency_alert")

	var (
		enabled   types.Bool
		threshold types.Int64
		syncType  types.String
		frequency types.Int64
	)

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, alert.AtName("enabled"), &enabled)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, alert.AtName("threshold_minutes"), &threshold)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("schedule").AtName("sync_type"), &syncType)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("schedule").AtName("frequency_minutes"), &frequency)...)

	if resp.Diagnostics.HasError() || !enabled.ValueBool() || threshold.IsNull() || threshold.IsUnknown() {
		return
	}

	at := alert.AtName("threshold_minutes")
	minutes := threshold.ValueInt64()

	switch {
	case minutes < 0:
		resp.Diagnostics.AddAttributeError(at, "Invalid threshold_minutes", "Latency threshold can not be negative")
	case minutes < 5 || minutes > 21600:
		resp.Diagnostics.AddAttributeError(at, "Invalid threshold_minutes",
			"Latency threshold should be greater than 5 minutes and less than 15 days")
	case syncType.ValueString() == "SCHEDULED" && !frequency.IsNull() && !frequency.IsUnknown() &&
		minutes < 2*frequency.ValueInt64():
		resp.Diagnostics.AddAttributeError(at, "Invalid threshold_minutes",
			"Latency threshold can not be less than twice the sync frequency")
	}
}

// validateSchedule checks that a SCHEDULED Pipeline has a frequency greater than 0.
func validateSchedule(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	schedule := path.Root("schedule")

	var (
		syncType  types.String
		frequency types.Int64
	)

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, schedule.AtName("sync_type"), &syncType)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, schedule.AtName("frequency_minutes"), &frequency)...)

	if resp.Diagnostics.HasError() || frequency.IsUnknown() || syncType.ValueString() != "SCHEDULED" {
		return
	}

	if frequency.IsNull() || frequency.ValueInt64() <= 0 {
		resp.Diagnostics.AddAttributeError(schedule.AtName("frequency_minutes"), "Invalid frequency_minutes",
			"The schedule.frequency_minutes field is required to create or modify a Pipeline when sync_type is "+
				"SCHEDULED. Specify a value greater than 0.")
	}
}

// validateFailureHandlingPolicy checks that PARTIAL has a threshold, and that a threshold is
// greater than 0.
func validateFailureHandlingPolicy(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	policy := path.Root("failure_handling_policy")

	var (
		level     types.String
		threshold types.Int64
	)

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, policy.AtName("object_failure_level"), &level)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, policy.AtName("object_failure_threshold"), &threshold)...)

	if resp.Diagnostics.HasError() || threshold.IsUnknown() {
		return
	}

	if (threshold.IsNull() && level.ValueString() == "PARTIAL") || (!threshold.IsNull() && threshold.ValueInt64() <= 0) {
		resp.Diagnostics.AddAttributeError(policy.AtName("object_failure_threshold"), "Invalid object_failure_threshold",
			"Object Failure Threshold in Pipeline Failure Handling Policy"+
				"(`$.failure_handling_policy.object_failure_threshold`) should be greater than 0.")
	}
}

// ModifyPlan warns when the plan replaces the Pipeline, and checks source_config against the
// connector's schema unless the provider skips plan-time validation.
func (r *pipeline) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan model.PipelineResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if req.State.Raw.IsNull() {
		// Only an imported Pipeline may leave source_config out: Hevo needs it to create one.
		if plan.SourceConfig.IsNull() && plan.SourceAuth.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("source_config"), "Missing source_config",
				"Source config(`$.source.config`) is required.")

			return
		}
	} else {
		warnOnReplacement(ctx, req, resp)
	}

	if r.GetClient() == nil || r.GetSkipPlanTimeValidation() || plan.SourceConfig.IsNull() ||
		plan.SourceConnectorID.IsUnknown() || !core.IsFullyKnown(plan.SourceConfig) {
		return
	}

	config, diags := core.DynamicToMap(plan.SourceConfig)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	schema, err := core.GetSourceConnectorSchema(ctx, r.GetClient(), r.GetMetadataCache(), plan.SourceConnectorID.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("source_connector_id"), "Unable to read the connector's schema",
			core.SchemaReadErrorDetail(err))

		return
	}

	core.ValidateConfig(config, schema, path.Root("source_config"), &resp.Diagnostics)
}

// replacingAttributes are the attributes whose change creates a new Pipeline.
var replacingAttributes = []path.Path{
	path.Root("source_connector_id"),
	path.Root("source_type"),
	path.Root("destination_id"),
	path.Root("destination_prefix"),
	path.Root("replication_type"),
	path.Root("failure_handling_policy").AtName("object_failure_threshold"),
}

// warnOnReplacement warns when the plan changes an attribute that replaces the Pipeline. The
// attributes' RequiresReplace modifiers are not visible to the resource's ModifyPlan, so the
// values are compared here. A value removed from the configuration does not replace it.
func warnOnReplacement(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var changed []string

	for _, p := range replacingAttributes {
		var planned, current attr.Value

		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, p, &planned)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, p, &current)...)

		if !planned.IsUnknown() && !planned.IsNull() && !planned.Equal(current) {
			changed = append(changed, p.String())
		}
	}

	if len(changed) > 0 {
		resp.Diagnostics.AddWarning("The Pipeline will be replaced",
			"A change to "+strings.Join(changed, ", ")+" creates a new Pipeline. The new Pipeline loads all "+
				"historical data again, and the old one is deleted.")
	}
}

func (r *pipeline) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan model.PipelineResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Create(ctx, defaultPipelineTimeout)
	resp.Diagnostics.Append(diags...)

	call, diags := r.createCall(plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	created, err := call.Do(ctx)
	current := created.Data

	if err != nil {
		// The Pipeline may exist although the request failed; recording it keeps it from being orphaned.
		var found bool

		if core.MayHaveBeenCreated(err) {
			var cancelRecovery context.CancelFunc

			ctx, cancelRecovery = core.RecoveryContext(ctx, err)
			defer cancelRecovery()

			current, found = core.FindCreatedPipeline(ctx, r.GetClient(), plan.Name.ValueString())
		}

		if !found {
			resp.Diagnostics.AddError("Unable to create Pipeline", core.ErrorDetail(err))

			return
		}

		resp.Diagnostics.AddWarning("The Pipeline was created although the request failed",
			fmt.Sprintf("Creating the Pipeline returned %q, but Pipeline %d named %q exists, so Terraform now "+
				"manages it.", err, current.ID, current.Name))
	}

	if core.IsTransitionalPipelineState(current.State) {
		if current, err = core.WaitForPipeline(ctx, r.GetClient(), current.ID); err != nil {
			resp.Diagnostics.AddError("Pipeline created but not settled", core.ErrorDetail(err))
		}
	}

	plan.ReadFromResponse(current)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pipeline) createCall(plan model.PipelineResourceModel) (*pipelines.CreatePipelineService, diag.Diagnostics) {
	config, diags := core.DynamicToMap(plan.SourceConfig)

	auth, d := sourceAuth(plan.SourceAuth)
	diags.Append(d...)

	destinationID, err := strconv.ParseInt(plan.DestinationID.ValueString(), 10, 64)
	if err != nil {
		diags.AddAttributeError(path.Root("destination_id"), "Invalid destination_id", core.ErrorDetail(err))
	}

	source := hevo.NewSource().
		Name(plan.SourceName.ValueString()).
		ConnectorID(plan.SourceConnectorID.ValueString()).
		Config(config)
	if !plan.SourceType.IsNull() && !plan.SourceType.IsUnknown() {
		source.Type(plan.SourceType.ValueString())
	}

	if auth != nil {
		source.Auth(auth)
	}

	call := r.GetClient().CreatePipeline().
		Name(plan.Name.ValueString()).
		Source(source).
		DestinationID(destinationID).
		DestinationPrefix(plan.DestinationPrefix.ValueString()).
		ReplicationType(plan.ReplicationType.ValueString()).
		LoadMode(plan.LoadMode.ValueString()).
		SchemaEvolution(plan.SchemaEvolution.ValueString()).
		Schedule(schedule(plan.Schedule)).
		FailureHandlingPolicy(failureHandlingPolicy(plan.FailureHandlingPolicy)).
		// Always created paused; hevo_pipeline_state enables it once its objects are selected.
		CreateDisabled(true)

	if plan.LatencyAlert != nil {
		call.LatencyAlert(latencyAlert(plan.LatencyAlert))
	}

	return call, diags
}

func (r *pipeline) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.PipelineResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id, err := state.PipelineID()
	if err != nil {
		resp.Diagnostics.AddError("Invalid Pipeline id in state", core.ErrorDetail(err))

		return
	}

	current, err := r.GetClient().GetPipeline().PipelineID(id).Do(ctx)
	if hevo.IsNotFound(err) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to read Pipeline", core.ErrorDetail(err))

		return
	}

	// source_config and source_auth are never returned: they keep their state values.
	state.ReadFromResponse(current.Data)

	if state.SourceAuth.IsUnknown() {
		state.SourceAuth = types.DynamicNull()
	}

	if state.SourceConfig.IsUnknown() {
		state.SourceConfig = types.DynamicNull()
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pipeline) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan, state model.PipelineResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Update(ctx, defaultPipelineTimeout)
	resp.Diagnostics.Append(diags...)

	id, err := state.PipelineID()
	if err != nil {
		resp.Diagnostics.AddError("Invalid Pipeline id in state", core.ErrorDetail(err))
	}

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if call := r.settingsUpdate(plan, state, id); call != nil {
		if !r.apply(ctx, id, "settings", func(ctx context.Context) error { _, err := call.Do(ctx); return err }, &resp.Diagnostics) {
			return
		}
	}

	call, diags := r.sourceUpdate(plan, state, id)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if call != nil {
		if !r.apply(ctx, id, "Source", func(ctx context.Context) error { _, err := call.Do(ctx); return err }, &resp.Diagnostics) {
			return
		}
	}

	current, err := r.GetClient().GetPipeline().PipelineID(id).Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Pipeline after update", core.ErrorDetail(err))

		return
	}

	plan.ReadFromResponse(current.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// apply sends one edit, retrying while the Pipeline is busy, then waits for Hevo to apply it.
func (r *pipeline) apply(ctx context.Context, id int64, what string, send func(context.Context) error, diags *diag.Diagnostics) bool {
	if err := core.RetryOnConflict(ctx, send); err != nil {
		diags.AddError("Unable to update the Pipeline's "+what, core.ErrorDetail(err))

		return false
	}

	if _, err := core.WaitForPipeline(ctx, r.GetClient(), id); err != nil {
		diags.AddError("The Pipeline's "+what+" update did not finish", core.ErrorDetail(err))

		return false
	}

	return true
}

// settingsUpdate builds the PATCH of the Pipeline's own settings, or nil when none changed.
func (r *pipeline) settingsUpdate(plan, state model.PipelineResourceModel, id int64) *pipelines.UpdatePipelineService {
	call := r.GetClient().UpdatePipeline().PipelineID(id)
	hasChange := false

	if !plan.Name.Equal(state.Name) {
		call.Name(plan.Name.ValueString())

		hasChange = true
	}

	if !plan.LoadMode.Equal(state.LoadMode) {
		call.LoadMode(plan.LoadMode.ValueString())

		hasChange = true
	}

	if !plan.SchemaEvolution.Equal(state.SchemaEvolution) {
		call.SchemaEvolution(plan.SchemaEvolution.ValueString())

		hasChange = true
	}

	if !equalSchedule(plan.Schedule, state.Schedule) {
		call.Schedule(schedule(plan.Schedule))

		hasChange = true
	}

	if !equalFailurePolicy(plan.FailureHandlingPolicy, state.FailureHandlingPolicy) {
		call.FailureHandlingPolicy(failureHandlingPolicy(plan.FailureHandlingPolicy))

		hasChange = true
	}

	if plan.LatencyAlert != nil && !equalLatencyAlert(plan.LatencyAlert, state.LatencyAlert) {
		call.LatencyAlert(latencyAlert(plan.LatencyAlert))

		hasChange = true
	}

	if !hasChange {
		return nil
	}

	return call
}

// sourceUpdate builds the PATCH of the Source, or nil when nothing changed. Config holds only the
// keys that changed; after an import, when state has no config, it holds all of them.
func (r *pipeline) sourceUpdate(plan, state model.PipelineResourceModel, id int64) (*pipelines.UpdatePipelineSourceService, diag.Diagnostics) {
	planConfig, diags := core.DynamicToMap(plan.SourceConfig)
	stateConfig, d := core.DynamicToMap(state.SourceConfig)
	diags.Append(d...)

	call := r.GetClient().UpdatePipelineSource().PipelineID(id)
	hasChange := false

	if !plan.SourceName.Equal(state.SourceName) {
		call.Name(plan.SourceName.ValueString())

		hasChange = true
	}

	// Right after an import, state has no source_config: Hevo never returns it. Like a config read
	// back on import, the configured one is taken as current, so nothing is sent for it; fields
	// Hevo fixes after creation would refuse a resend.
	if stateConfig != nil {
		if changed := core.ChangedConfig(planConfig, stateConfig); len(changed) > 0 {
			call.Config(changed)

			hasChange = true
		}
	} else if planConfig != nil {
		diags.AddAttributeWarning(path.Root("source_config"), "source_config recorded, not sent",
			"State had no source_config, as after an import, and Hevo does not return a Source's settings, so "+
				"source_config is recorded as written without being checked against Hevo. Later changes to it "+
				"are sent.")
	}

	if !plan.SourceAuth.Equal(state.SourceAuth) && !plan.SourceAuth.IsNull() {
		auth, d := sourceAuth(plan.SourceAuth)
		diags.Append(d...)
		call.Auth(auth)

		hasChange = true
	}

	if !hasChange {
		return nil, diags
	}

	return call, diags
}

func (r *pipeline) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.PipelineResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := state.Timeouts.Delete(ctx, defaultPipelineTimeout)
	resp.Diagnostics.Append(diags...)

	id, err := state.PipelineID()
	if err != nil {
		resp.Diagnostics.AddError("Invalid Pipeline id in state", core.ErrorDetail(err))
	}

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err = core.RetryOnConflict(ctx, func(ctx context.Context) error {
		_, err := r.GetClient().DeletePipeline().PipelineID(id).Do(ctx)

		return err
	})
	if err != nil && !hevo.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete Pipeline", core.ErrorDetail(err))
	}
}
