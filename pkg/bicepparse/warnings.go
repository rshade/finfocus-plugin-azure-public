package bicepparse

const (
	// WarningResourceSkipped indicates a resource was omitted because its
	// condition or its parent's evaluated to false, or its type is unsupported.
	WarningResourceSkipped = "resource_skipped"

	// WarningConditionUnresolved indicates a resource condition could not be
	// statically evaluated, so the resource was included.
	WarningConditionUnresolved = "condition_unresolved"

	// WarningModuleSkipped indicates an external Bicep registry or template spec
	// module was not fetched offline.
	WarningModuleSkipped = "module_skipped"

	// WarningNestedDeploymentSkipped indicates a linked ARM deployment
	// (templateLink) was not fetched offline.
	WarningNestedDeploymentSkipped = "nested_deployment_skipped"

	// WarningLoopUnresolved indicates a loop count could not be statically
	// evaluated, so one instance was included.
	WarningLoopUnresolved = "loop_unresolved"

	// WarningPropertyUnresolved indicates an unresolved value that
	// UnknownProperties cannot name, such as a member of an object in a list.
	WarningPropertyUnresolved = "property_unresolved"

	// WarningLocationAssumed indicates a child whose parent could not be
	// identified, so it took the location of the only declared candidates.
	WarningLocationAssumed = "location_assumed"

	// WarningParametersSkipped indicates a parameter file, or an
	// options.parameters entry, that applies to no template.
	WarningParametersSkipped = "parameters_skipped"

	// WarningAttributesTruncated indicates properties left out of a descriptor
	// to fit the attribute size limit. UnknownProperties lists them.
	WarningAttributesTruncated = "attributes_truncated"

	// WarningEmptyTemplate indicates no supported resources or warnings were
	// produced from the input.
	WarningEmptyTemplate = "empty_template"
)
