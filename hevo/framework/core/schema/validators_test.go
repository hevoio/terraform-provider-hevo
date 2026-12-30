package schema

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestNumericID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value types.String
		valid bool
	}{
		{"id", types.StringValue("42"), true},
		{"largest id", types.StringValue("9223372036854775807"), true},
		{"null", types.StringNull(), true},
		{"unknown", types.StringUnknown(), true},
		{"name", types.StringValue("abc"), false},
		{"empty", types.StringValue(""), false},
		{"zero", types.StringValue("0"), false},
		{"negative", types.StringValue("-4"), false},
		{"leading zero", types.StringValue("042"), false},
		{"plus sign", types.StringValue("+42"), false},
		{"space", types.StringValue(" 42"), false},
		{"too large", types.StringValue("9223372036854775808"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := &validator.StringResponse{}
			NumericID().ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("account_id"), ConfigValue: tt.value}, resp)

			if got := !resp.Diagnostics.HasError(); got != tt.valid {
				t.Errorf("NumericID(%s) valid = %t, want %t", tt.value, got, tt.valid)
			}
		})
	}
}
