package schema

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

// GitSSHKeyResourceSchema is the schema of hevo_git_ssh_key.
func GitSSHKeyResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "An SSH key a Git Clone Transformation project reads its repository with. Add `public_key` to " +
			"the repository as a read-only deploy key, then pass `id` as the project's `account_id`. A key serves one " +
			"project and is deleted with it: Hevo has no call to delete a key on its own, so destroying this " +
			"resource only removes it from state. A new repository needs a new key; tie the key to the repository " +
			"with `replace_triggered_by`, as in the example.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The key's id, the project's `account_id`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"public_key": schema.StringAttribute{
				Computed:      true,
				Description:   "The OpenSSH public key to add to the repository.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"fingerprint": schema.StringAttribute{
				Computed:      true,
				Description:   "The key's SHA256 fingerprint.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}
