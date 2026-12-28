package resources

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hevoio/hevo-go-sdk"

	"github.com/hevoio/terraform-provider-hevo/hevo/framework/core"
)

// parseID reads a numeric id held as a Terraform string, reporting an error on attribute when it
// isn't one.
func parseID(value types.String, attribute string, diags *diag.Diagnostics) int64 {
	id, err := strconv.ParseInt(value.ValueString(), 10, 64)
	if err != nil {
		diags.AddAttributeError(path.Root(attribute), "Invalid "+attribute,
			fmt.Sprintf("%s must be a numeric id; got %q.", attribute, value.ValueString()))
	}

	return id
}

// replacedBy returns the attributes among paths whose planned value differs from state. The
// attributes' RequiresReplace modifiers are not visible to a resource's ModifyPlan, so the values
// are compared here.
func replacedBy(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, paths ...path.Path) []string {
	var changed []string

	for _, p := range paths {
		var planned, current attr.Value

		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, p, &planned)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, p, &current)...)

		if !planned.IsUnknown() && !planned.IsNull() && !planned.Equal(current) {
			changed = append(changed, p.String())
		}
	}

	return changed
}

// importIDParts splits an import id of the form "a:b" into its numeric first part and its second
// part.
func importIDParts(id, format string, diags *diag.Diagnostics) (string, string, bool) {
	first, second, ok := strings.Cut(id, ":")
	if _, err := strconv.ParseInt(first, 10, 64); !ok || err != nil || second == "" {
		diags.AddError("Invalid import id", fmt.Sprintf("Import by %s; got %q.", format, id))

		return "", "", false
	}

	return first, second, true
}

// readInto refreshes a resource's state from get, which reads the object with the id in the state's
// id attribute. A not found object is removed from state, so the next plan recreates it.
func readInto[M, T any](
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
	what string,
	idOf func(*M) types.String,
	get func(context.Context, int64) (T, error),
	apply func(*M, T),
) {
	var state M

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id := parseID(idOf(&state), "id", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := get(ctx, id)
	if hevo.IsNotFound(err) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to read the "+what, core.ErrorDetail(err))

		return
	}

	apply(&state, current)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
