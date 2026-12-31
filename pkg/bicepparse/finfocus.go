package bicepparse

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// Parse implements the FinFocus CostParseService RPC contract by delegating to
// the pure-Go ParseFiles/ParseDir engine and adapting Result to ParseResponse.
func Parse(ctx context.Context, req *finfocusv1.ParseRequest) (*finfocusv1.ParseResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	if err := pluginsdk.ValidateParseRequest(req, Limits()); err != nil {
		return nil, err
	}
	opts, err := parseOptions(req.GetOptions())
	if err != nil {
		return nil, err
	}

	pureOpts := Options{
		Location:   opts.location,
		Parameters: opts.parameters,
	}

	var res *Result
	if req.GetRootPath() != "" {
		res, err = ParseDir(ctx, req.GetFormat(), req.GetRootPath(), pureOpts)
	} else {
		files := make(map[string][]byte, len(req.GetFiles().GetFiles()))
		for _, f := range req.GetFiles().GetFiles() {
			files[f.GetPath()] = f.GetContent()
		}
		res, err = ParseFiles(ctx, req.GetFormat(), files, pureOpts)
	}
	if err != nil {
		return nil, mapParseErrorToGRPC(err)
	}

	resp, err := resultToProto(res)
	if err != nil {
		return nil, err
	}
	if err = pluginsdk.ValidateParseResponse(req, resp); err != nil {
		return nil, status.Errorf(codes.Internal, "parse response validation failed: %v", err)
	}
	return resp, nil
}

func mapParseErrorToGRPC(err error) error {
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.Is(err, ErrUnsupportedFormat):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, ErrLimitExceeded):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func resultToProto(res *Result) (*finfocusv1.ParseResponse, error) {
	resp := &finfocusv1.ParseResponse{
		Resources: make([]*finfocusv1.ParsedResource, 0, len(res.Resources)),
	}
	warnings := res.Warnings
	for _, r := range res.Resources {
		attrs, dropped, err := fitAttributes(r.Attributes)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "encode attributes for %s: %v", r.SourceID, err)
		}
		unknowns := r.UnknownProperties
		if len(dropped) > 0 {
			unknowns = append(slices.Clone(unknowns), dropped...)
			slices.Sort(unknowns)
			warnings = append(warnings, Warning{
				Severity: SeverityWarning,
				Code:     WarningAttributesTruncated,
				Message:  "properties left out to fit the attribute size limit: " + strings.Join(dropped, ", "),
				SourceID: r.SourceID,
			})
		}
		// Cloud tags stay in attributes.tags. Descriptor tags are pricing
		// inputs, so a cloud tag named "tier" there would change the price.
		resp.Resources = append(resp.Resources, &finfocusv1.ParsedResource{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: r.PulumiType,
				Sku:          r.SKU,
				Region:       r.Region,
				Attributes:   attrs,
			},
			SourceId:          r.SourceID,
			UnknownProperties: unknowns,
		})
	}
	sortPureWarnings(warnings)
	resp.Warnings = warningsToProto(warnings)
	return resp, nil
}

func warningsToProto(warnings []Warning) []*finfocusv1.ParseWarning {
	out := make([]*finfocusv1.ParseWarning, 0, len(warnings))
	for _, w := range warnings {
		sev := finfocusv1.ParseWarningSeverity_PARSE_WARNING_SEVERITY_WARNING
		if w.Severity == SeverityInfo {
			sev = finfocusv1.ParseWarningSeverity_PARSE_WARNING_SEVERITY_INFO
		}
		out = append(out, &finfocusv1.ParseWarning{
			Severity: sev,
			Code:     w.Code,
			Message:  w.Message,
			SourceId: w.SourceID,
		})
	}
	return out
}

// fitAttributes encodes attributes, leaving out the largest properties until the
// rest fit pluginsdk.MaxAttributesBytes. It returns the names left out.
func fitAttributes(values map[string]any) (*structpb.Struct, []string, error) {
	attrs, err := structpb.NewStruct(values)
	if err != nil {
		return nil, nil, err
	}
	total := proto.Size(attrs)
	if total <= pluginsdk.MaxAttributesBytes {
		return attrs, nil, nil
	}
	fields := attrs.GetFields()
	sizes := make(map[string]int, len(fields))
	for key, val := range fields {
		sizes[key] = proto.Size(&structpb.Struct{Fields: map[string]*structpb.Value{key: val}})
	}
	largestFirst := sortedMapKeys(sizes)
	slices.SortStableFunc(largestFirst, func(a, b string) int { return sizes[b] - sizes[a] })

	var dropped []string
	for _, key := range largestFirst {
		if total <= pluginsdk.MaxAttributesBytes {
			break
		}
		delete(fields, key)
		total -= sizes[key]
		dropped = append(dropped, key)
	}
	return attrs, dropped, nil
}
