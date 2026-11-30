package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestJSONAttrFromNilSwarmValueStaysUnset(t *testing.T) {
	t.Parallel()

	var health map[string]interface{}
	var ulimits []map[string]interface{}

	cases := []struct {
		name    string
		current types.String
		raw     interface{}
	}{
		{name: "nil interface", current: types.StringNull(), raw: nil},
		{name: "nil map", current: types.StringNull(), raw: health},
		{name: "nil slice", current: types.StringNull(), raw: ulimits},
		{name: "stored null string", current: types.StringValue("null"), raw: health},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := jsonAttrFrom(tc.current, tc.raw)
			if !got.IsNull() {
				t.Fatalf("jsonAttrFrom() = %q, want null", got.ValueString())
			}
		})
	}
}

func TestJSONAttrFromKeepsConfiguredValueWhenAPIOmitsIt(t *testing.T) {
	t.Parallel()

	var health map[string]interface{}
	current := types.StringValue(`{"Test":["CMD","pg_isready"]}`)
	got := jsonAttrFrom(current, health)
	if got.ValueString() != current.ValueString() {
		t.Fatalf("jsonAttrFrom() = %q, want configured value", got.ValueString())
	}
}

func TestJSONAttrFromEncodesPresentObject(t *testing.T) {
	t.Parallel()

	raw := map[string]interface{}{"Condition": "any"}
	got := jsonAttrFrom(types.StringNull(), raw)
	if got.IsNull() || !jsonSemanticallyEqual(got.ValueString(), `{"Condition":"any"}`) {
		t.Fatalf("jsonAttrFrom() = %#v", got)
	}
}
