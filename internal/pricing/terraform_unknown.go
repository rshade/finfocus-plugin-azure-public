package pricing

import (
	"slices"
	"strings"
)

// terraformUnknownTag lists the properties a Terraform plan does not know until
// apply. FinFocus core sends it as an attribute, and leaves those properties out.
const terraformUnknownTag = "terraform:unknownProperties"

// terraformUnknown reports whether the plan lists property itself as unknown. A
// field inside property does not count: core then sends the rest of the block.
func terraformUnknown(tags map[string]string, property string) bool {
	return slices.Contains(strings.Split(tags[terraformUnknownTag], ","), property)
}
