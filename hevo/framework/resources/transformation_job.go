package resources

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"
	transformationjobs "github.com/hevoio/hevo-go-sdk/transformation_jobs"
	"github.com/robfig/cron/v3"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

const defaultTransformationJobTimeout = 20 * time.Minute

// TransformationJob is the hevo_transformation_job resource.
func TransformationJob() resource.Resource {
	return &transformationJob{}
}

type transformationJob struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure      = (*transformationJob)(nil)
	_ resource.ResourceWithImportState    = (*transformationJob)(nil)
	_ resource.ResourceWithModifyPlan     = (*transformationJob)(nil)
	_ resource.ResourceWithValidateConfig = (*transformationJob)(nil)
)

func (r *transformationJob) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_transformation_job"
}

func (r *transformationJob) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.TransformationJobResourceSchema(ctx)
}

func (r *transformationJob) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Import a job by its numeric id; got %q.", req.ID))

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan warns when the plan replaces the job, and checks dbt_commands against the commands Hevo
// runs and a cron schedule's form and gap between runs, unless the provider skips plan-time
// validation.
func (r *transformationJob) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	if !req.State.Raw.IsNull() {
		if changed := replacedBy(ctx, req, resp, path.Root("project_id"), path.Root("job_type")); len(changed) > 0 {
			resp.Diagnostics.AddWarning("The Transformation job will be replaced",
				"A change to "+strings.Join(changed, ", ")+" creates a new job. The old job is deleted first, and its "+
					"run history goes with it.")
		}
	}

	if r.GetSkipPlanTimeValidation() {
		return
	}

	var commands types.List

	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("dbt_commands"), &commands)...)

	for i, command := range commands.Elements() {
		s, ok := command.(types.String)
		if !ok || s.IsUnknown() || s.IsNull() || isValidDbtCommand(s.ValueString()) {
			continue
		}

		resp.Diagnostics.AddAttributeError(path.Root("dbt_commands").AtListIndex(i), "Unsupported dbt command",
			fmt.Sprintf("%q isn't a command Hevo runs. Use dbt followed by one of: %s.",
				s.ValueString(), strings.Join(validDbtCommands, ", ")))
	}

	var schedule types.Object

	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("schedule"), &schedule)...)
	validateCron(schedule, &resp.Diagnostics)
}

// validateCron checks that a cron schedule has five fields and leaves at least
// minCronIntervalMinutes between runs.
func validateCron(schedule types.Object, diags *diag.Diagnostics) {
	if schedule.IsNull() || schedule.IsUnknown() {
		return
	}

	expression, ok := schedule.Attributes()["cron_expression"].(types.String)
	if !ok || expression.IsNull() || expression.IsUnknown() {
		return
	}

	attribute := path.Root("schedule").AtName("cron_expression")

	switch value := expression.ValueString(); {
	case !isFiveFieldCron(value):
		diags.AddAttributeError(attribute, "Invalid cron expression",
			fmt.Sprintf("schedule.cron_expression must have five fields: minute, hour, day of month, month and day "+
				"of week, such as \"30 2 * * 1-5\"; got %q.", value))
	case cronTooFrequent(value, time.Now()):
		diags.AddAttributeError(attribute, "Cron runs too often",
			fmt.Sprintf("schedule.cron_expression runs more often than every %d minutes. Leave at least %d minutes "+
				"between runs.", minCronIntervalMinutes, minCronIntervalMinutes))
	}
}

// cronField is what a field of Hevo's cron can hold: numbers, names, *, ranges, steps and lists.
var cronField = regexp.MustCompile(`^[0-9A-Za-z*/,-]+$`)

// isFiveFieldCron reports whether an expression has the form of Hevo's cron. Values are left to
// Hevo, whose parser accepts some that cronParser doesn't, such as 7 for Sunday.
func isFiveFieldCron(expression string) bool {
	fields := strings.Fields(expression)
	if len(fields) != 5 {
		return false
	}

	for _, field := range fields {
		if !cronField.MatchString(field) {
			return false
		}
	}

	return true
}

const (
	minCronIntervalMinutes = 5
	cronRunsChecked        = 60
)

// cronParser reads five-field cron, without descriptors such as @hourly, which Hevo doesn't accept.
var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// cronTooFrequent reports whether two of the expression's next runs after now are less than
// minCronIntervalMinutes apart, checking as many runs as Hevo does. An expression that doesn't
// parse is left to Hevo.
func cronTooFrequent(expression string, now time.Time) bool {
	schedule, err := cronParser.Parse(expression)
	if err != nil {
		return false
	}

	prev := schedule.Next(now.UTC())
	for range cronRunsChecked {
		next := schedule.Next(prev)
		if next.IsZero() {
			return false
		}

		if next.Sub(prev) < minCronIntervalMinutes*time.Minute {
			return true
		}

		prev = next
	}

	return false
}

// validDbtCommands are the dbt commands Hevo runs, apart from deps, which it always runs first.
var validDbtCommands = []string{
	"build", "clean", "compile", "debug", "docs generate", "docs serve", "init", "list", "parse", "run", "seed",
	"snapshot", "source freshness", "test",
}

func isValidDbtCommand(command string) bool {
	words := strings.Fields(command)
	if len(words) < 2 || words[0] != "dbt" {
		return false
	}

	for _, valid := range validDbtCommands {
		validWords := strings.Fields(valid)
		if len(words) > len(validWords) && strings.Join(words[1:1+len(validWords)], " ") == valid {
			return true
		}
	}

	return false
}

func isDbtDeps(command string) bool {
	words := strings.Fields(command)

	return len(words) > 1 && words[0] == "dbt" && words[1] == "deps"
}

// triggersByJobType are the triggers each job type takes.
var triggersByJobType = map[string][]string{
	transformationjobs.JobTypeDeploy: {
		transformationjobs.TriggerScheduled, transformationjobs.TriggerOnPipelineSync, transformationjobs.TriggerOnDemand,
	},
	transformationjobs.JobTypeCI:    {transformationjobs.TriggerOnPullRequest, transformationjobs.TriggerOnDemand},
	transformationjobs.JobTypeMerge: {transformationjobs.TriggerOnMerge, transformationjobs.TriggerOnDemand},
}

// ValidateConfig applies the API's rules on which settings go with which job type and trigger, so
// a mistake shows at plan time. A rule is skipped while a value it needs is unknown.
//
//nolint:gocyclo // one flat list of the API's rules
func (r *transformationJob) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var (
		jobType, trigger, deferral types.String
		freshness, docs            types.Bool
		integrationIDs, commands   types.List
		schedule                   types.Object
	)

	get := func(name string, target any) {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), target)...)
	}
	get("job_type", &jobType)
	get("trigger", &trigger)
	get("deferral_environment_id", &deferral)
	get("run_source_freshness", &freshness)
	get("generate_docs_on_run", &docs)
	get("integration_ids", &integrationIDs)
	get("dbt_commands", &commands)
	get("schedule", &schedule)

	if resp.Diagnostics.HasError() {
		return
	}

	for i, command := range commands.Elements() {
		if s, ok := command.(types.String); ok && !s.IsUnknown() && isDbtDeps(s.ValueString()) {
			resp.Diagnostics.AddAttributeError(path.Root("dbt_commands").AtListIndex(i), "dbt deps isn't needed",
				"Hevo runs dbt deps before the job's commands. Remove it from dbt_commands.")
		}
	}

	if !jobType.IsUnknown() && !trigger.IsUnknown() {
		allowed := triggersByJobType[jobType.ValueString()]
		if !slices.Contains(allowed, trigger.ValueString()) {
			resp.Diagnostics.AddAttributeError(path.Root("trigger"), "Trigger not allowed for this job type",
				fmt.Sprintf("A %s job takes trigger %s.", jobType.ValueString(), strings.Join(allowed, ", ")))
		}
	}

	if !trigger.IsUnknown() {
		scheduled := trigger.ValueString() == transformationjobs.TriggerScheduled
		afterSync := trigger.ValueString() == transformationjobs.TriggerOnPipelineSync

		switch {
		case scheduled && schedule.IsNull():
			resp.Diagnostics.AddAttributeError(path.Root("schedule"), "Missing schedule",
				"Set schedule for a SCHEDULED job.")
		case !scheduled && !schedule.IsNull() && !schedule.IsUnknown():
			resp.Diagnostics.AddAttributeError(path.Root("schedule"), "schedule without a SCHEDULED trigger",
				"schedule is used only with trigger = \"SCHEDULED\". Remove it.")
		}

		switch {
		case afterSync && integrationIDs.IsNull():
			resp.Diagnostics.AddAttributeError(path.Root("integration_ids"), "Missing integration_ids",
				"Set integration_ids to the Pipeline whose syncs start an ON_PIPELINE_SYNC job.")
		case !afterSync && !integrationIDs.IsNull() && !integrationIDs.IsUnknown():
			resp.Diagnostics.AddAttributeError(path.Root("integration_ids"), "integration_ids without an ON_PIPELINE_SYNC trigger",
				"integration_ids is used only with trigger = \"ON_PIPELINE_SYNC\". Remove it.")
		}
	}

	if !jobType.IsUnknown() {
		deploy := jobType.ValueString() == transformationjobs.JobTypeDeploy

		for name, value := range map[string]types.Bool{"run_source_freshness": freshness, "generate_docs_on_run": docs} {
			switch {
			case deploy && value.IsNull():
				resp.Diagnostics.AddAttributeError(path.Root(name), "Missing "+name, "DEPLOY jobs require "+name+".")
			case !deploy && !value.IsNull():
				resp.Diagnostics.AddAttributeError(path.Root(name), name+" is for DEPLOY jobs",
					name+" is used only by DEPLOY jobs. Remove it.")
			}
		}

		if deploy && !deferral.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("deferral_environment_id"), "deferral_environment_id is for CI and MERGE jobs",
				"DEPLOY jobs don't defer. Remove deferral_environment_id.")
		}
	}

	validateTransformationSchedule(schedule, &resp.Diagnostics)
}

// validateTransformationSchedule checks that a schedule sets the one field its type uses.
func validateTransformationSchedule(schedule types.Object, diags *diag.Diagnostics) {
	if schedule.IsNull() || schedule.IsUnknown() {
		return
	}

	attrs := schedule.Attributes()

	scheduleType, ok := attrs["schedule_type"].(types.String)
	if !ok || scheduleType.IsUnknown() {
		return
	}

	fields := map[string]string{
		"TIME_OF_DAY": "run_at", "FIXED_INTERVAL": "interval_hours", "CRON": "cron_expression",
	}
	want := fields[scheduleType.ValueString()]

	for _, field := range []string{"run_at", "interval_hours", "cron_expression"} {
		set := !attrs[field].IsNull()

		switch {
		case field == want && !set:
			diags.AddAttributeError(path.Root("schedule").AtName(field), "Missing "+field,
				fmt.Sprintf("A %s schedule needs %s.", scheduleType.ValueString(), field))
		case field != want && set:
			diags.AddAttributeError(path.Root("schedule").AtName(field), field+" not used by this schedule",
				fmt.Sprintf("%s is used only by a %s schedule. Remove it.", field, scheduleTypeOf(fields, field)))
		}
	}

	if scheduleType.ValueString() == "CRON" && !attrs["run_on_days"].IsNull() {
		diags.AddAttributeError(path.Root("schedule").AtName("run_on_days"), "run_on_days with a CRON schedule",
			"Put the days in cron_expression instead.")
	}
}

func scheduleTypeOf(fields map[string]string, field string) string {
	for scheduleType, f := range fields {
		if f == field {
			return scheduleType
		}
	}

	return ""
}

// jobSettings are the setters the job's create and update calls share.
type jobSettings[S any] interface {
	JobName(value string) S
	EnvironmentID(value int64) S
	JobType(value string) S
	DbtCommands(values ...string) S
	Trigger(value string) S
	RunSourceFreshness(value bool) S
	GenerateDocsOnRun(value bool) S
	Schedule(value *transformationjobs.Schedule) S
	IntegrationIDs(values ...int64) S
	DeferralEnvironmentID(value int64) S
}

// withJobSettings sets every planned setting on a create or update call. The API takes the whole
// job, so a setting left out of the plan is cleared.
func withJobSettings[S jobSettings[S]](call S, plan model.TransformationJobResourceModel, diags *diag.Diagnostics) S {
	call.JobName(plan.Name.ValueString())
	call.EnvironmentID(parseID(plan.EnvironmentID, "environment_id", diags))
	call.JobType(plan.JobType.ValueString())
	call.Trigger(plan.Trigger.ValueString())

	call.DbtCommands(stringsOf(plan.DbtCommands.Elements())...)

	if !plan.RunSourceFreshness.IsNull() {
		call.RunSourceFreshness(plan.RunSourceFreshness.ValueBool())
	}

	if !plan.GenerateDocsOnRun.IsNull() {
		call.GenerateDocsOnRun(plan.GenerateDocsOnRun.ValueBool())
	}

	if !plan.DeferralEnvironmentID.IsNull() {
		call.DeferralEnvironmentID(parseID(plan.DeferralEnvironmentID, "deferral_environment_id", diags))
	}

	if !plan.IntegrationIDs.IsNull() {
		ids := []int64{}
		for _, id := range stringsOf(plan.IntegrationIDs.Elements()) {
			ids = append(ids, parseID(types.StringValue(id), "integration_ids", diags))
		}

		call.IntegrationIDs(ids...)
	}

	if plan.Schedule != nil {
		call.Schedule(transformationSchedule(plan.Schedule))
	}

	return call
}

// transformationSchedule builds the SDK schedule from its Terraform value.
func transformationSchedule(s *model.TransformationScheduleModel) *transformationjobs.Schedule {
	schedule := hevo.NewTransformationSchedule().ScheduleType(s.ScheduleType.ValueString())

	if !s.RunAt.IsNull() {
		schedule.RunAt(s.RunAt.ValueString())
	}

	if !s.IntervalHours.IsNull() {
		schedule.IntervalHours(int(s.IntervalHours.ValueInt64()))
	}

	if !s.CronExpression.IsNull() {
		schedule.CronExpression(s.CronExpression.ValueString())
	}

	if !s.RunOnDays.IsNull() {
		schedule.RunOnDays(stringsOf(s.RunOnDays.Elements())...)
	}

	return schedule
}

// stringsOf returns the strings among a list's or set's elements.
func stringsOf(elements []attr.Value) []string {
	values := make([]string, 0, len(elements))

	for _, element := range elements {
		if s, ok := element.(types.String); ok {
			values = append(values, s.ValueString())
		}
	}

	return values
}

func (r *transformationJob) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan model.TransformationJobResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	timeout, diags := plan.Timeouts.Create(ctx, defaultTransformationJobTimeout)
	resp.Diagnostics.Append(diags...)

	projectID := parseID(plan.ProjectID, "project_id", &resp.Diagnostics)
	call := withJobSettings(r.GetClient().CreateTransformationJob().ProjectID(projectID), plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	created, err := call.Do(ctx)
	current := created.Data

	if err != nil {
		// The job may exist although the request failed; recording it keeps it from being orphaned.
		var found bool

		if core.MayHaveBeenCreated(err) {
			recoveryCtx, cancel := core.RecoveryContext(ctx, err)
			defer cancel()

			current, found = core.FindCreatedTransformationJob(recoveryCtx, r.GetClient(), projectID, plan.Name.ValueString())
		}

		if !found {
			resp.Diagnostics.AddError("Unable to create the Transformation job", core.ErrorDetail(err))

			return
		}

		resp.Diagnostics.AddWarning("The Transformation job was created although the request failed",
			fmt.Sprintf("Creating the job returned %q, but job %d named %q exists, so Terraform now manages it.",
				err, current.ID, current.JobName))
	}

	r.settle(ctx, current, plan, &resp.State, &resp.Diagnostics)
}

// settle waits for the job to leave a transitional status and records it. A job that ends FAILED
// is recorded with an error, so Terraform marks it tainted instead of losing it.
func (r *transformationJob) settle(
	ctx context.Context,
	current transformationjobs.Job,
	plan model.TransformationJobResourceModel,
	state *tfsdk.State,
	diags *diag.Diagnostics,
) {
	var err error

	if core.IsTransitionalJobStatus(current.Status) || current.Status == transformationjobs.JobStatusFailed {
		var settled transformationjobs.Job

		settled, err = core.WaitForTransformationJob(ctx, r.GetClient(), current.ID)
		if settled.ID != 0 {
			current = settled
		}
	}

	plan.ReadFromResponse(current)
	diags.Append(state.Set(ctx, &plan)...)

	if err != nil {
		diags.AddError("The Transformation job did not become active", core.ErrorDetail(err))
	}
}

//nolint:dupl // the same read over a different call and type
func (r *transformationJob) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	readInto(ctx, req, resp, "Transformation job",
		func(m *model.TransformationJobResourceModel) types.String { return m.ID },
		func(ctx context.Context, id int64) (transformationjobs.Job, error) {
			current, err := r.GetClient().GetTransformationJob().JobID(id).Do(ctx)

			return current.Data, err
		},
		(*model.TransformationJobResourceModel).ReadFromResponse)
}

// Update replaces the job's settings, retrying while the job is busy, and waits for Hevo to set up
// its trigger again. A disabled job stays disabled.
func (r *transformationJob) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var plan, state model.TransformationJobResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	timeout, diags := plan.Timeouts.Update(ctx, defaultTransformationJobTimeout)
	resp.Diagnostics.Append(diags...)

	id := parseID(state.ID, "id", &resp.Diagnostics)
	call := withJobSettings(r.GetClient().UpdateTransformationJob().JobID(id), plan, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var updated transformationjobs.JobResponse

	err := core.RetryOnConflict(ctx, func(ctx context.Context) error {
		var err error

		updated, err = call.Do(ctx)

		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update the Transformation job", core.ErrorDetail(err))

		return
	}

	r.settle(ctx, updated.Data, plan, &resp.State, &resp.Diagnostics)
}

// Delete deletes the job and waits until it is gone: the job keeps its name while Hevo deletes it,
// so a replacement with the same name would fail.
func (r *transformationJob) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	var state model.TransformationJobResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	timeout, diags := state.Timeouts.Delete(ctx, defaultTransformationJobTimeout)
	resp.Diagnostics.Append(diags...)

	id := parseID(state.ID, "id", &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := core.RetryOnConflict(ctx, func(ctx context.Context) error {
		_, err := r.GetClient().DeleteTransformationJob().JobID(id).Do(ctx)

		return err
	})
	if hevo.IsNotFound(err) {
		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to delete the Transformation job", core.ErrorDetail(err))

		return
	}

	if err := core.WaitForTransformationJobGone(ctx, r.GetClient(), id); err != nil {
		resp.Diagnostics.AddError("The Transformation job is still being deleted", core.ErrorDetail(err))
	}
}
