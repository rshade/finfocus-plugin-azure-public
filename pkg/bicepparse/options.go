package bicepparse

import (
	"math"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	optionLocationKey   = "location"
	optionParametersKey = "parameters"
	decimalBase         = 10
	floatBitSize        = 64
)

type parsedOptions struct {
	location   string
	parameters map[string]any
}

// parseOptions validates and extracts the strict Bicep/ARM options allowlist.
// Only "location" (scalar string) and "parameters" (map of scalar strings,
// numbers, or booleans) are accepted.
func parseOptions(opts *structpb.Struct) (parsedOptions, error) {
	result := parsedOptions{
		parameters: make(map[string]any),
	}
	if opts == nil || len(opts.GetFields()) == 0 {
		return result, nil
	}

	for key, val := range opts.GetFields() {
		switch key {
		case optionLocationKey:
			loc, err := parseLocationOption(val)
			if err != nil {
				return parsedOptions{}, err
			}
			result.location = loc
		case optionParametersKey:
			if err := parseParametersOption(val, result.parameters); err != nil {
				return parsedOptions{}, err
			}
		default:
			return parsedOptions{}, status.Errorf(codes.InvalidArgument, "options.%s is unknown", key)
		}
	}

	return result, nil
}

func parseLocationOption(val *structpb.Value) (string, error) {
	if val == nil {
		return "", status.Errorf(codes.InvalidArgument, "options.%s must be a string", optionLocationKey)
	}
	strVal, ok := val.GetKind().(*structpb.Value_StringValue)
	if !ok {
		return "", status.Errorf(codes.InvalidArgument, "options.%s must be a string", optionLocationKey)
	}
	return strVal.StringValue, nil
}

func parseParametersOption(val *structpb.Value, out map[string]any) error {
	if val == nil {
		return status.Errorf(codes.InvalidArgument, "options.%s must be an object", optionParametersKey)
	}
	paramStruct, ok := val.GetKind().(*structpb.Value_StructValue)
	if !ok || paramStruct.StructValue == nil {
		return status.Errorf(codes.InvalidArgument, "options.%s must be an object", optionParametersKey)
	}
	for paramKey, paramVal := range paramStruct.StructValue.GetFields() {
		if paramKey == "" {
			return status.Errorf(
				codes.InvalidArgument,
				"options.%s keys must be non-empty",
				optionParametersKey,
			)
		}
		scalar, err := scalarOptionValue(paramKey, paramVal)
		if err != nil {
			return err
		}
		out[paramKey] = scalar
	}
	return nil
}

func scalarOptionValue(paramKey string, val *structpb.Value) (any, error) {
	if val == nil {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"options.%s.%s must be a scalar value",
			optionParametersKey,
			paramKey,
		)
	}
	switch kind := val.GetKind().(type) {
	case *structpb.Value_StringValue:
		return kind.StringValue, nil
	case *structpb.Value_NumberValue:
		if math.IsNaN(kind.NumberValue) || math.IsInf(kind.NumberValue, 0) {
			return nil, status.Errorf(
				codes.InvalidArgument,
				"options.%s.%s must be a finite number",
				optionParametersKey,
				paramKey,
			)
		}
		if n, isInt := toInt64(kind.NumberValue); isInt {
			return n, nil
		}
		return kind.NumberValue, nil
	case *structpb.Value_BoolValue:
		return kind.BoolValue, nil
	default:
		return nil, status.Errorf(
			codes.InvalidArgument,
			"options.%s.%s must be a string, number, or boolean",
			optionParametersKey,
			paramKey,
		)
	}
}

// coerceOption converts an options.parameters scalar to the declared parameter
// type. FinFocus core sends every command-line parameter as a string.
func coerceOption(decl *paramDecl, val any) (any, error) {
	text, ok := formatScalar(val)
	if !ok {
		return nil, errInvalid("options.%s.%s has type %T; use a string, bool, int, int64, or float64",
			optionParametersKey, decl.Name, val)
	}
	typ := strings.ToLower(strings.TrimSuffix(decl.Type, "?"))
	switch {
	case typ == "int":
		n, err := strconv.ParseInt(strings.TrimSpace(text), decimalBase, floatBitSize)
		if err != nil {
			return nil, errInvalid("options.%s.%s must be an integer", optionParametersKey, decl.Name)
		}
		return n, nil
	case typ == "bool":
		switch strings.ToLower(strings.TrimSpace(text)) {
		case literalTrue:
			return true, nil
		case literalFalse:
			return false, nil
		default:
			return nil, errInvalid("options.%s.%s must be true or false", optionParametersKey, decl.Name)
		}
	case typ == "string":
		return text, nil
	case typ == "array", typ == "object", strings.HasSuffix(typ, "[]"):
		return nil, errInvalid("options.%s.%s is declared as %s; only scalar parameters can be overridden",
			optionParametersKey, decl.Name, decl.Type)
	default:
		return val, nil
	}
}
