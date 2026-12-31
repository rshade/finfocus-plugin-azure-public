package pricing

import (
	"context"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/logging"
	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

// Compile-time check that Calculator implements pluginsdk.CostParseProvider.
var _ pluginsdk.CostParseProvider = (*Calculator)(nil)

// Parse parses Azure Bicep and ARM deployment JSON templates into normalized
// ResourceDescriptor entries and structured warnings without making network
// calls or calculating costs. Attributes are never logged, and neither is a parse
// error, because its text can quote the template.
func (c *Calculator) Parse(
	ctx context.Context,
	req *finfocusv1.ParseRequest,
) (*finfocusv1.ParseResponse, error) {
	start := time.Now()
	log := logging.RequestLogger(ctx, c.logger)

	resp, err := bicepparse.Parse(ctx, req)
	if err != nil {
		log.Warn().
			Str("format", req.GetFormat()).
			Str("code", status.Code(err).String()).
			Msg("template parse failed")
		return nil, err
	}

	log.Info().
		Str("format", req.GetFormat()).
		Int("resources", len(resp.GetResources())).
		Int("warnings", len(resp.GetWarnings())).
		Int64(pluginsdk.FieldDurationMs, time.Since(start).Milliseconds()).
		Msg("template parsed")

	return resp, nil
}
