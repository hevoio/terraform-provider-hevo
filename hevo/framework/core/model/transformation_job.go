package model

import (
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	transformationjobs "github.com/hevoio/hevo-go-sdk/transformation_jobs"
)

// dbtDeps is the command Hevo puts before a job's own commands.
const dbtDeps = "dbt deps"

// TransformationJobResourceModel is the Terraform value of hevo_transformation_job.
type TransformationJobResourceModel struct {
	ID                    types.String                 `tfsdk:"id"`
	ProjectID             types.String                 `tfsdk:"project_id"`
	EnvironmentID         types.String                 `tfsdk:"environment_id"`
	Name                  types.String                 `tfsdk:"name"`
	JobType               types.String                 `tfsdk:"job_type"`
	Trigger               types.String                 `tfsdk:"trigger"`
	DbtCommands           types.List                   `tfsdk:"dbt_commands"`
	Schedule              *TransformationScheduleModel `tfsdk:"schedule"`
	IntegrationIDs        types.List                   `tfsdk:"integration_ids"`
	DeferralEnvironmentID types.String                 `tfsdk:"deferral_environment_id"`
	RunSourceFreshness    types.Bool                   `tfsdk:"run_source_freshness"`
	GenerateDocsOnRun     types.Bool                   `tfsdk:"generate_docs_on_run"`
	Status                types.String                 `tfsdk:"status"`
	StatusReason          types.String                 `tfsdk:"status_reason"`
	CreatedAt             types.String                 `tfsdk:"created_at"`
	CreatedBy             types.String                 `tfsdk:"created_by"`
	Timeouts              timeouts.Value               `tfsdk:"timeouts"`
}

// TransformationScheduleModel is a SCHEDULED job's schedule.
type TransformationScheduleModel struct {
	ScheduleType   types.String `tfsdk:"schedule_type"`
	RunAt          types.String `tfsdk:"run_at"`
	IntervalHours  types.Int64  `tfsdk:"interval_hours"`
	CronExpression types.String `tfsdk:"cron_expression"`
	RunOnDays      types.Set    `tfsdk:"run_on_days"`
}

// ReadFromResponse sets every field from the job's details. The leading "dbt deps" that Hevo adds
// is left out of dbt_commands, so the commands match the configuration.
func (m *TransformationJobResourceModel) ReadFromResponse(j transformationjobs.Job) {
	m.ID = idValue(j.ID)
	m.ProjectID = idValue(j.ProjectID)
	m.EnvironmentID = idValue(j.EnvironmentID)
	m.Name = types.StringValue(j.JobName)
	m.JobType = types.StringValue(j.JobType)
	m.Trigger = types.StringValue(j.Trigger)
	m.DbtCommands = stringList(WithoutDbtDeps(j.DbtCommands))
	m.Schedule = readTransformationSchedule(j.Schedule)
	m.DeferralEnvironmentID = optionalID(j.DeferralEnvironmentID)
	m.RunSourceFreshness = optionalBool(j.RunSourceFreshness)
	m.GenerateDocsOnRun = optionalBool(j.GenerateDocsOnRun)
	m.Status = types.StringValue(j.Status)
	m.StatusReason = optionalString(j.StatusReason)
	m.CreatedAt = millisToRFC3339(j.CreatedAt)
	m.CreatedBy = idValue(j.CreatedBy)

	if len(j.IntegrationIDs) == 0 {
		m.IntegrationIDs = types.ListNull(types.StringType)
	} else {
		ids := make([]string, len(j.IntegrationIDs))
		for i, id := range j.IntegrationIDs {
			ids[i] = strconv.FormatInt(id, 10)
		}

		m.IntegrationIDs = stringList(ids)
	}
}

// WithoutDbtDeps drops the "dbt deps" Hevo puts first.
func WithoutDbtDeps(commands []string) []string {
	if len(commands) > 0 && commands[0] == dbtDeps {
		return commands[1:]
	}

	return commands
}

func readTransformationSchedule(s *transformationjobs.ScheduleResponse) *TransformationScheduleModel {
	if s == nil || s.ScheduleType == "" {
		return nil
	}

	schedule := &TransformationScheduleModel{
		ScheduleType:   types.StringValue(s.ScheduleType),
		RunAt:          optionalString(s.RunAt),
		IntervalHours:  types.Int64Null(),
		CronExpression: optionalString(s.CronExpression),
		RunOnDays:      types.SetNull(types.StringType),
	}

	if s.IntervalHours != nil {
		schedule.IntervalHours = types.Int64Value(int64(*s.IntervalHours))
	}

	if len(s.RunOnDays) > 0 {
		days := make([]attr.Value, len(s.RunOnDays))
		for i, day := range s.RunOnDays {
			days[i] = types.StringValue(day)
		}

		schedule.RunOnDays = types.SetValueMust(types.StringType, days)
	}

	return schedule
}

func stringList(values []string) types.List {
	elements := make([]attr.Value, len(values))
	for i, v := range values {
		elements[i] = types.StringValue(v)
	}

	return types.ListValueMust(types.StringType, elements)
}

func optionalID(id *int64) types.String {
	if id == nil {
		return types.StringNull()
	}

	return idValue(*id)
}

func optionalBool(b *bool) types.Bool {
	if b == nil {
		return types.BoolNull()
	}

	return types.BoolValue(*b)
}

// TransformationJobStateResourceModel is the Terraform value of hevo_transformation_job_state.
type TransformationJobStateResourceModel struct {
	ID       types.String   `tfsdk:"id"`
	JobID    types.String   `tfsdk:"job_id"`
	Paused   types.Bool     `tfsdk:"paused"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}
