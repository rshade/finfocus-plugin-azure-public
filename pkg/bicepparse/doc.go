// Package bicepparse parses Azure Bicep (.bicep, .bicepparam) and ARM
// deployment JSON templates into normalized FinFocus ResourceDescriptor
// messages and structured warnings without Azure authentication, external
// subprocesses, or network calls.
//
// It has zero imports from internal/* and can be imported directly by other
// FinFocus repositories or standalone Go tools.
package bicepparse
