package resources

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk/git"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core/model"
	hevoschema "github.com/hevoio/terraform-provider-hevo/hevo/framework/core/schema"
)

// GitSSHKey is the hevo_git_ssh_key resource.
func GitSSHKey() resource.Resource {
	return &gitSSHKey{}
}

type gitSSHKey struct {
	core.ProviderResource
}

var (
	_ resource.ResourceWithConfigure   = (*gitSSHKey)(nil)
	_ resource.ResourceWithImportState = (*gitSSHKey)(nil)
)

func (r *gitSSHKey) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_ssh_key"
}

func (r *gitSSHKey) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = hevoschema.GitSSHKeyResourceSchema()
}

func (r *gitSSHKey) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Import an SSH key by its numeric id; got %q.", req.ID))

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *gitSSHKey) Create(ctx context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	created, err := r.GetClient().CreateGitSSHKey().Do(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create the SSH key", core.ErrorDetail(err))

		return
	}

	var state model.GitSSHKeyResourceModel

	state.ReadFromResponse(created.Data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

//nolint:dupl // the same read over a different call and type
func (r *gitSSHKey) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.GetClient() == nil {
		core.AddUnconfiguredClientError(&resp.Diagnostics)

		return
	}

	readInto(ctx, req, resp, "SSH key",
		func(m *model.GitSSHKeyResourceModel) types.String { return m.ID },
		func(ctx context.Context, id int64) (git.GitSSHKey, error) {
			current, err := r.GetClient().GetGitSSHKey().KeyID(id).Do(ctx)

			return current.Data, err
		},
		(*model.GitSSHKeyResourceModel).ReadFromResponse)
}

// Update is never called: the key has no settings.
func (r *gitSSHKey) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

// Delete only forgets the key: Hevo deletes it with the project that uses it.
func (r *gitSSHKey) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("The SSH key is kept in Hevo",
		"Hevo has no call to delete an SSH key: it is deleted with the project that uses it. A key that no "+
			"project used stays in your team, unused.")
}
