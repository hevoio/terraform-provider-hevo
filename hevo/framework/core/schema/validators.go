package schema

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// numericID checks that a string is a Hevo id: a positive whole number.
type numericID struct{}

// NumericID is the validator of an attribute that holds a Hevo id.
func NumericID() validator.String {
	return numericID{}
}

func (numericID) Description(_ context.Context) string {
	return "value must be a numeric id"
}

func (v numericID) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (numericID) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid id",
			fmt.Sprintf("%s must be a numeric Hevo id, such as 42; got %q.", req.Path, value))
	}
}

func numericIDs() []validator.String {
	return []validator.String{NumericID()}
}

func numericIDList() validator.List {
	return listvalidator.ValueStringsAre(NumericID())
}

func numericIDKeys() validator.Map {
	return mapvalidator.KeysAre(NumericID())
}
