// Package meterdrift checks that Azure Retail Prices meters selected by the
// plugin still exist and remain unambiguous, and verifies each resource case
// quotes cleanly through pricing.Calculator.
package meterdrift

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/pricing"
)

// Status classifies a single meter check or case quote result.
type Status string

const (
	// StatusOK means the meter or quote matched cleanly.
	StatusOK Status = "ok"

	// StatusMissing means no open Consumption row matched, or the quote failed
	// with NotFound or another non-inconclusive error.
	StatusMissing Status = "missing"

	// StatusDuplicate means conflicting open Consumption rows matched at the
	// same tierMinimumUnits, or the quote failed with an ambiguity error.
	StatusDuplicate Status = "duplicate"

	// StatusInconclusive means a transient API failure or timeout prevented
	// determining whether drift occurred.
	StatusInconclusive Status = "inconclusive"
)

// Exit codes returned by the meter-drift CLI.
const (
	ExitOK           = 0
	ExitDrift        = 1
	ExitInconclusive = 2
	ExitError        = 3
)

const (
	defaultCurrency              = "USD"
	priceTypeConsumption         = "Consumption"
	defaultInvalidResponseRetry  = 3
	defaultInvalidResponseWait   = 2 * time.Second
	serviceFoundryModels         = "Foundry Models"
	invalidProjectedCostRespText = "invalid projected cost response"
)

// Meter identifies one Azure Retail Prices meter row.
type Meter struct {
	Region    string
	Service   string
	Product   string
	SkuName   string
	MeterName string
	Unit      string
}

// Case pairs a resource descriptor with the meters its quote selects.
type Case struct {
	Name     string
	Resource *finfocusv1.ResourceDescriptor
	Meters   []Meter
}

// Result records the outcome of one meter check or one case quote check.
type Result struct {
	Case    string
	Meter   Meter
	IsQuote bool
	Status  Status
	Detail  string
}

// Option customizes Check behavior.
type Option func(*checkOptions)

type checkOptions struct {
	logger               zerolog.Logger
	invalidResponseRetry int
	invalidResponseWait  time.Duration
	wait                 func(context.Context, time.Duration) error
}

// WithLogger sets the structured logger used by Check.
func WithLogger(logger zerolog.Logger) Option {
	return func(o *checkOptions) {
		o.logger = logger
	}
}

// WithInvalidResponseRetries sets how many times an invalid API response is retried.
func WithInvalidResponseRetries(retries int) Option {
	return func(o *checkOptions) {
		if retries >= 0 {
			o.invalidResponseRetry = retries
		}
	}
}

// WithInvalidResponseWait sets the delay between invalid-response retries.
func WithInvalidResponseWait(wait time.Duration) Option {
	return func(o *checkOptions) {
		if wait > 0 {
			o.invalidResponseWait = wait
		}
	}
}

// WithWait injects a sleep implementation for retries.
func WithWait(fn func(context.Context, time.Duration) error) Option {
	return func(o *checkOptions) {
		if fn != nil {
			o.wait = fn
		}
	}
}

func defaultWait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Check verifies every listed meter in each case sequentially through prices
// and then quotes each case through pricing.Calculator using the same cache.
// It returns one Result per meter plus one Result per case quote.
func Check(
	ctx context.Context,
	prices *azureclient.CachedClient,
	cases []Case,
	opts ...Option,
) []Result {
	cfg := checkOptions{
		logger:               zerolog.Nop(),
		invalidResponseRetry: defaultInvalidResponseRetry,
		invalidResponseWait:  defaultInvalidResponseWait,
		wait:                 defaultWait,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	calc := pricing.NewCalculator(cfg.logger, prices)
	total := 0
	for _, c := range cases {
		total += len(c.Meters) + 1
	}
	results := make([]Result, 0, total)

	for _, c := range cases {
		for _, m := range c.Meters {
			results = append(results, checkMeter(ctx, prices, c.Name, m, cfg))
		}
		results = append(results, checkQuote(ctx, calc, c, cfg))
	}
	return results
}

func checkMeter(
	ctx context.Context,
	prices *azureclient.CachedClient,
	caseName string,
	meter Meter,
	cfg checkOptions,
) Result {
	res := Result{
		Case:  caseName,
		Meter: meter,
	}
	if prices == nil {
		res.Status = StatusInconclusive
		res.Detail = "pricing client is nil"
		return res
	}

	query := meterPriceQuery(meter)
	var (
		cached azureclient.CachedResult
		err    error
	)
	for attempt := 0; ; attempt++ {
		cached, err = prices.GetPrices(ctx, query)
		if err == nil || !errors.Is(err, azureclient.ErrInvalidResponse) || attempt >= cfg.invalidResponseRetry {
			break
		}
		cfg.logger.Warn().
			Str("case", caseName).
			Str("meter", meter.MeterName).
			Int("attempt", attempt+1).
			Err(err).
			Msg("retrying invalid retail prices response")
		if waitErr := cfg.wait(ctx, cfg.invalidResponseWait); waitErr != nil {
			err = waitErr
			break
		}
	}

	if err != nil {
		if errors.Is(err, azureclient.ErrNotFound) {
			res.Status = StatusMissing
			res.Detail = "no open Consumption row matches meter"
			return res
		}
		if isInconclusiveClientError(err) {
			res.Status = StatusInconclusive
			res.Detail = err.Error()
			return res
		}
		res.Status = StatusMissing
		res.Detail = err.Error()
		return res
	}

	res.Status, res.Detail = evaluateMeterRows(cached.Items, meter)
	return res
}

func meterPriceQuery(m Meter) azureclient.PriceQuery {
	query := azureclient.PriceQuery{
		ArmRegionName: m.Region,
		ServiceName:   m.Service,
		ProductName:   m.Product,
		CurrencyCode:  defaultCurrency,
	}
	if m.Region == "" || m.Service == serviceFoundryModels {
		query.SkuName = m.SkuName
	}
	return query
}

func evaluateMeterRows(items []azureclient.PriceItem, meter Meter) (Status, string) {
	now := time.Now()
	var matched []azureclient.PriceItem
	for i := range items {
		item := items[i]
		if !meterRowMatches(item, meter, now) {
			continue
		}
		matched = append(matched, item)
	}
	if len(matched) == 0 {
		return StatusMissing, "no open Consumption row matches meter"
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].TierMinimumUnits != matched[j].TierMinimumUnits {
			return matched[i].TierMinimumUnits < matched[j].TierMinimumUnits
		}
		ci, cj := normalizedCurrency(matched[i].CurrencyCode), normalizedCurrency(matched[j].CurrencyCode)
		if ci != cj {
			return ci < cj
		}
		return matched[i].RetailPrice < matched[j].RetailPrice
	})

	prev := matched[0]
	for _, item := range matched[1:] {
		if item.TierMinimumUnits != prev.TierMinimumUnits {
			prev = item
			continue
		}
		prevCur := normalizedCurrency(prev.CurrencyCode)
		cur := normalizedCurrency(item.CurrencyCode)
		if item.RetailPrice != prev.RetailPrice || cur != prevCur {
			return StatusDuplicate, fmt.Sprintf(
				"conflicting open rows at tierMinimumUnits %g: %g %s vs %g %s",
				item.TierMinimumUnits,
				prev.RetailPrice,
				prevCur,
				item.RetailPrice,
				cur,
			)
		}
	}
	return StatusOK, ""
}

func meterRowMatches(item azureclient.PriceItem, meter Meter, now time.Time) bool {
	if !item.InForce(now) {
		return false
	}
	if item.Type != priceTypeConsumption {
		return false
	}
	if meter.Region != "" && item.ArmRegionName != meter.Region {
		return false
	}
	return item.ServiceName == meter.Service &&
		item.ProductName == meter.Product &&
		item.SkuName == meter.SkuName &&
		item.MeterName == meter.MeterName &&
		item.UnitOfMeasure == meter.Unit
}

func normalizedCurrency(code string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return defaultCurrency
	}
	return trimmed
}

func checkQuote(
	ctx context.Context,
	calc *pricing.Calculator,
	c Case,
	cfg checkOptions,
) Result {
	res := Result{
		Case:    c.Name,
		Meter:   Meter{Region: c.Resource.GetRegion()},
		IsQuote: true,
	}

	var err error
	for attempt := 0; ; attempt++ {
		_, err = calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{
			Resource: c.Resource,
		})
		if err == nil || !isInvalidResponseGRPCError(err) || attempt >= cfg.invalidResponseRetry {
			break
		}
		cfg.logger.Warn().
			Str("case", c.Name).
			Int("attempt", attempt+1).
			Err(err).
			Msg("retrying case quote after invalid retail prices response")
		if waitErr := cfg.wait(ctx, cfg.invalidResponseWait); waitErr != nil {
			err = waitErr
			break
		}
	}

	if err == nil {
		res.Status = StatusOK
		return res
	}

	res.Status, res.Detail = classifyQuoteError(err)
	return res
}

func classifyQuoteError(err error) (Status, string) {
	if isInconclusiveClientError(err) || isInconclusiveGRPCError(err) {
		return StatusInconclusive, "quote: " + errorMessage(err)
	}
	msg := errorMessage(err)
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "ambiguous") || strings.Contains(lower, "differ across regions") {
		return StatusDuplicate, "quote: " + msg
	}
	return StatusMissing, "quote: " + msg
}

func errorMessage(err error) string {
	if st, ok := status.FromError(err); ok {
		return st.Message()
	}
	return err.Error()
}

func isInconclusiveClientError(err error) bool {
	return errors.Is(err, azureclient.ErrRateLimited) ||
		errors.Is(err, azureclient.ErrServiceUnavailable) ||
		errors.Is(err, azureclient.ErrRequestFailed) ||
		errors.Is(err, azureclient.ErrInvalidResponse) ||
		errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled)
}

func isInconclusiveGRPCError(err error) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch st.Code() {
	case codes.ResourceExhausted, codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
		return true
	case codes.Internal:
		return !strings.Contains(st.Message(), invalidProjectedCostRespText) &&
			!strings.Contains(st.Message(), azureclient.ErrPaginationLimitExceeded.Error())
	case codes.OK, codes.Unknown, codes.InvalidArgument, codes.NotFound,
		codes.AlreadyExists, codes.PermissionDenied, codes.FailedPrecondition,
		codes.Aborted, codes.OutOfRange, codes.Unimplemented, codes.DataLoss,
		codes.Unauthenticated:
		return false
	}
	return false
}

func isInvalidResponseGRPCError(err error) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	return st.Code() == codes.Internal && strings.Contains(st.Message(), azureclient.ErrInvalidResponse.Error())
}

// ExitCode returns the CLI exit code for a slice of check results:
// 1 if any drift (missing or duplicate) occurred, 2 if only inconclusive
// results occurred, and 0 if all checks passed.
func ExitCode(results []Result) int {
	hasDrift := false
	hasInconclusive := false
	for _, r := range results {
		switch r.Status {
		case StatusMissing, StatusDuplicate:
			hasDrift = true
		case StatusInconclusive:
			hasInconclusive = true
		case StatusOK:
		}
	}
	if hasDrift {
		return ExitDrift
	}
	if hasInconclusive {
		return ExitInconclusive
	}
	return ExitOK
}
