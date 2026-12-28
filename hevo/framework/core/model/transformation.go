package model

import (
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk/git"
	transformationenvironments "github.com/hevoio/hevo-go-sdk/transformation_environments"
	transformationprojects "github.com/hevoio/hevo-go-sdk/transformation_projects"
)

// GitSSHKeyResourceModel is the Terraform value of hevo_git_ssh_key.
type GitSSHKeyResourceModel struct {
	ID          types.String `tfsdk:"id"`
	PublicKey   types.String `tfsdk:"public_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

// ReadFromResponse sets every field from the API's key.
func (m *GitSSHKeyResourceModel) ReadFromResponse(k git.GitSSHKey) {
	m.ID = idValue(k.ID)
	m.PublicKey = types.StringValue(k.PublicKey)
	m.Fingerprint = types.StringValue(k.Fingerprint)
}

// TransformationProjectResourceModel is the Terraform value of hevo_transformation_project.
type TransformationProjectResourceModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	GitProvider         types.String `tfsdk:"git_provider"`
	RepoURL             types.String `tfsdk:"repo_url"`
	AccountID           types.String `tfsdk:"account_id"`
	ProjectSubdirectory types.String `tfsdk:"project_subdirectory"`
	RepoName            types.String `tfsdk:"repo_name"`
	CreatedAt           types.String `tfsdk:"created_at"`
	CreatedBy           types.String `tfsdk:"created_by"`
}

// ReadFromResponse sets every field from the API's project. A repository URL that Hevo stored
// without a trailing ".git" or "/", and a subdirectory that Hevo stored normalized, keep the
// configured spelling, so neither shows as drift.
func (m *TransformationProjectResourceModel) ReadFromResponse(p transformationprojects.Project) {
	m.ID = idValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.GitProvider = types.StringValue(p.GitProvider)
	m.AccountID = idValue(p.GitAccountID)
	m.RepoName = types.StringValue(p.RepoName)
	m.CreatedAt = millisToRFC3339(p.CreatedAt)
	m.CreatedBy = idValue(p.CreatedBy)

	if m.ProjectSubdirectory.IsUnknown() ||
		normalizeSubdirectory(m.ProjectSubdirectory.ValueString()) != normalizeSubdirectory(p.ProjectSubdirectory) {
		m.ProjectSubdirectory = optionalString(p.ProjectSubdirectory)
	}

	if m.RepoURL.IsNull() || m.RepoURL.IsUnknown() || normalizeRepoURL(m.RepoURL.ValueString()) != normalizeRepoURL(p.RepoURL) {
		m.RepoURL = types.StringValue(p.RepoURL)
	}
}

// normalizeSubdirectory is the subdirectory as Hevo stores it: no leading or trailing slashes, no
// empty or "." segments, and "" for the repository root.
func normalizeSubdirectory(dir string) string {
	var segments []string

	for segment := range strings.SplitSeq(dir, "/") {
		if s := strings.TrimSpace(segment); s != "" && s != "." {
			segments = append(segments, s)
		}
	}

	return strings.Join(segments, "/")
}

func normalizeRepoURL(u string) string {
	return strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git")
}

// idValue is a sequence id as Terraform holds ids: a string, or null for none.
func idValue(id int64) types.String {
	if id == 0 {
		return types.StringNull()
	}

	return types.StringValue(strconv.FormatInt(id, 10))
}

// optionalString is null for an empty string, which the API returns for a setting left out.
func optionalString(s string) types.String {
	if s == "" {
		return types.StringNull()
	}

	return types.StringValue(s)
}

// TransformationEnvironmentResourceModel is the Terraform value of hevo_transformation_environment.
type TransformationEnvironmentResourceModel struct {
	ID               types.String `tfsdk:"id"`
	ProjectID        types.String `tfsdk:"project_id"`
	Name             types.String `tfsdk:"name"`
	Type             types.String `tfsdk:"type"`
	DefaultSchema    types.String `tfsdk:"default_schema"`
	DestinationID    types.String `tfsdk:"destination_id"`
	UseCustomBranch  types.Bool   `tfsdk:"use_custom_branch"`
	CustomBranchName types.String `tfsdk:"custom_branch_name"`
	CreatedAt        types.String `tfsdk:"created_at"`
	CreatedBy        types.String `tfsdk:"created_by"`
}

// ReadFromResponse sets every field the API returns; ProjectID is kept, since it is the path.
func (m *TransformationEnvironmentResourceModel) ReadFromResponse(e transformationenvironments.Environment) {
	m.ID = idValue(e.ID)
	m.Name = types.StringValue(e.Name)
	m.Type = types.StringValue(e.Type)
	m.DefaultSchema = types.StringValue(e.DefaultSchema)
	m.DestinationID = idValue(e.DestinationID)
	m.UseCustomBranch = types.BoolValue(e.UseCustomBranch)
	m.CustomBranchName = optionalString(e.CustomBranchName)
	m.CreatedAt = millisToRFC3339(e.CreatedAt)
	m.CreatedBy = idValue(e.CreatedBy)
}

// TransformationEnvironmentVariableResourceModel is the Terraform value of
// hevo_transformation_environment_variable.
type TransformationEnvironmentVariableResourceModel struct {
	ID                  types.String `tfsdk:"id"`
	ProjectID           types.String `tfsdk:"project_id"`
	Key                 types.String `tfsdk:"key"`
	ProjectDefaultValue types.String `tfsdk:"project_default_value"`
	EnvironmentValues   types.Map    `tfsdk:"environment_values"`
}

// ReadFromResponse sets the values from the API's variable. A masked secret keeps the value in
// state, or is left out when state has none, as after an import. It reports whether any masked
// value had to be left out.
func (m *TransformationEnvironmentVariableResourceModel) ReadFromResponse(v transformationenvironments.Variable) bool {
	m.ID = types.StringValue(m.ProjectID.ValueString() + ":" + v.Key)
	m.Key = types.StringValue(v.Key)
	dropped := false

	switch {
	case v.ProjectDefaultValue == nil:
		m.ProjectDefaultValue = types.StringNull()
	case *v.ProjectDefaultValue != transformationenvironments.SecretMask:
		m.ProjectDefaultValue = types.StringValue(*v.ProjectDefaultValue)
	case m.ProjectDefaultValue.IsNull():
		dropped = true
	}

	values, droppedValue := readEnvironmentValues(m.EnvironmentValues, v.EnvironmentValues)
	m.EnvironmentValues = values

	return dropped || droppedValue
}

// readEnvironmentValues returns the API's environment values, keeping the state value of a masked
// secret, and reports whether a masked value had to be left out. An empty map in state stays
// empty, so a configured {} doesn't plan a change on every run.
func readEnvironmentValues(current types.Map, api []transformationenvironments.EnvironmentValue) (types.Map, bool) {
	known := map[string]string{}

	if !current.IsNull() && !current.IsUnknown() {
		for k, value := range current.Elements() {
			if s, ok := value.(types.String); ok {
				known[k] = s.ValueString()
			}
		}
	}

	values := map[string]attr.Value{}
	dropped := false

	for _, ev := range api {
		key := strconv.FormatInt(ev.EnvironmentID, 10)

		switch value, ok := known[key]; {
		case ev.Value != transformationenvironments.SecretMask:
			values[key] = types.StringValue(ev.Value)
		case ok:
			values[key] = types.StringValue(value)
		default:
			dropped = true
		}
	}

	switch {
	case len(values) > 0:
		return types.MapValueMust(types.StringType, values), dropped
	case !current.IsNull() && !current.IsUnknown() && len(current.Elements()) == 0:
		return current, dropped
	default:
		return types.MapNull(types.StringType), dropped
	}
}
