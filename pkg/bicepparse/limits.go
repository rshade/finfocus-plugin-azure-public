package bicepparse

import "github.com/rshade/finfocus-spec/sdk/go/pluginsdk"

const (
	// FormatBicep is the CostParseService format identifier for Bicep templates.
	FormatBicep = "bicep"

	// FormatARM is the CostParseService format identifier for ARM JSON templates.
	FormatARM = "arm"

	// InputModeContent indicates in-memory named file content submission.
	InputModeContent = "content"

	// InputModePath indicates root-confined local directory traversal submission.
	InputModePath = "path"

	// DefaultMaxInputBytes is the advertised cumulative raw input byte cap (1 MiB).
	DefaultMaxInputBytes int64 = 1 << 20

	// MaxNestingDepth caps AST nesting depth and recursive expression evaluation.
	MaxNestingDepth = 64

	// MaxModuleDepth caps nested local Bicep module and inline ARM deployment depth.
	MaxModuleDepth = 8

	// MaxLoopIterations caps iterations per Bicep for-expression or ARM copy loop.
	MaxLoopIterations = 256

	// MaxEvalSteps caps expression evaluation steps per Parse request.
	MaxEvalSteps = 1_000_000

	// MaxEvalBytes caps total string bytes produced during evaluation per request.
	MaxEvalBytes = 16 << 20
)

// Limits returns the parser's advertised CostParseService limits.
func Limits() *pluginsdk.ParseLimits {
	return &pluginsdk.ParseLimits{
		Formats:       []string{FormatBicep, FormatARM},
		InputModes:    []string{InputModeContent, InputModePath},
		MaxInputBytes: DefaultMaxInputBytes,
	}
}

// ParseMetadata returns the discovery metadata keys advertising Bicep and ARM
// template parsing.
func ParseMetadata() map[string]string {
	limits := Limits()
	info := &pluginsdk.PluginInfo{}
	pluginsdk.WithParseLimits(limits.Formats, limits.InputModes, limits.MaxInputBytes)(info)
	return info.Metadata
}
