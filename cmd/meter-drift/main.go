// Command meter-drift checks that every Azure Retail Prices meter selected by
// the plugin still exists and remains unambiguous.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/meterdrift"
)

const (
	defaultTimeout    = 10 * time.Minute
	reportFileMode    = 0o600
	defaultRetryCount = -1
)

type runConfig struct {
	baseURL  string
	cases    []meterdrift.Case
	retryMax int
}

func main() {
	os.Exit(runWithConfig(os.Args[1:], os.Stdout, os.Stderr, runConfig{
		retryMax: defaultRetryCount,
	}))
}

func runWithConfig(args []string, stdout, stderr io.Writer, cfg runConfig) int {
	logger := zerolog.New(stderr).With().Timestamp().Logger()

	fs := flag.NewFlagSet("meter-drift", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var reportPath string
	var timeout time.Duration
	fs.StringVar(&reportPath, "report", "", "path to write Markdown report (default stdout)")
	fs.DurationVar(&timeout, "timeout", defaultTimeout, "overall timeout for the check run")

	if err := fs.Parse(args); err != nil {
		logger.Error().Err(err).Msg("failed to parse flags")
		return meterdrift.ExitError
	}
	if fs.NArg() > 0 {
		logger.Error().Strs("args", fs.Args()).Msg("unexpected positional arguments")
		return meterdrift.ExitError
	}
	if timeout <= 0 {
		logger.Error().Dur("timeout", timeout).Msg("timeout must be positive")
		return meterdrift.ExitError
	}

	clientCfg := azureclient.DefaultConfig()
	clientCfg.Logger = logger
	if cfg.baseURL != "" {
		clientCfg.BaseURL = cfg.baseURL
	}
	if cfg.retryMax >= 0 {
		clientCfg.RetryMax = cfg.retryMax
	}

	client, err := azureclient.NewClient(clientCfg)
	if err != nil {
		logger.Error().Err(err).Msg("failed to create azure retail prices client")
		return meterdrift.ExitError
	}

	cacheCfg := azureclient.DefaultCacheConfig()
	cacheCfg.Logger = logger
	cached, err := azureclient.NewCachedClient(client, cacheCfg)
	if err != nil {
		client.Close()
		logger.Error().Err(err).Msg("failed to create cached retail prices client")
		return meterdrift.ExitError
	}
	defer cached.Close()

	cases := cfg.cases
	if cases == nil {
		cases = meterdrift.Cases()
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	logger.Info().Int("cases", len(cases)).Dur("timeout", timeout).Msg("starting meter drift check")
	results := meterdrift.Check(ctx, cached, cases, meterdrift.WithLogger(logger))
	report := meterdrift.Report(results)

	if writeErr := writeReport(reportPath, report, stdout); writeErr != nil {
		logger.Error().Err(writeErr).Str("report", reportPath).Msg("failed to write report")
		return meterdrift.ExitError
	}

	code := meterdrift.ExitCode(results)
	logger.Info().
		Int("exit_code", code).
		Int64("cache_hits", cached.Stats().Hits.Load()).
		Int64("cache_misses", cached.Stats().Misses.Load()).
		Msg("meter drift check finished")
	return code
}

func writeReport(path, report string, stdout io.Writer) error {
	if path == "" {
		_, err := io.WriteString(stdout, report)
		return err
	}
	if err := os.WriteFile(path, []byte(report), reportFileMode); err != nil {
		return fmt.Errorf("write report %q: %w", path, err)
	}
	return nil
}
