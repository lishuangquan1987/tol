package jsonx

import "testing"

func TestSchemaRecursiveRefOnChildInstanceIsAllowed(t *testing.T) {
	schema := `{
		"$defs": {
			"node": {
				"type": "object",
				"properties": {
					"name": {"type": "string"},
					"child": {"$ref": "#/$defs/node"}
				},
				"required": ["name"]
			}
		},
		"$ref": "#/$defs/node"
	}`
	valid := `{"name":"root","child":{"name":"leaf","child":{"name":"grand"}}}`
	issues, err := ValidateSchema(valid, schema)
	if err != nil || len(issues) != 0 {
		t.Fatalf("legitimate recursive schema on nested child failed: issues=%+v err=%v", issues, err)
	}
	invalid := `{"name":"root","child":{"child":{"name":"grand"}}}`
	issues, err = ValidateSchema(invalid, schema)
	if err != nil {
		t.Fatalf("recursive schema should return validation issue, got fatal error: %v", err)
	}
	if len(issues) != 1 || issues[0].Path != "$.child" || issues[0].Key != "schema.required" {
		t.Fatalf("recursive schema issue = %+v, want required at $.child", issues)
	}
}
