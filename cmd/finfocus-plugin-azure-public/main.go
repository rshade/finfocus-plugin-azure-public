// Package main provides the entry point for the finfocus-plugin-azure-public plugin.
// This plugin implements cost estimation for Azure public cloud resources using
// the unauthenticated Azure Retail Prices API.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/pricing"
)

// version is the plugin version, set at build time via ldflags.
// Example: go build -ldflags "-X main.version=1.0.0" ./cmd/finfocus-plugin-azure-public.
var version = "dev"

// main is the entry point that delegates to run() and handles exit codes.
// This pattern ensures all defer statements execute properly before process exit.
func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

// run contains the main application logic, returning an error on failure.
// This function configures logging, initializes the plugin instance,
// and runs the plugin server until a shutdown signal is received.
func run() error {
	// Parse log level from environment using SDK (FINFOCUS_LOG_LEVEL > LOG_LEVEL > info)
	level := zerolog.InfoLevel
	lvl := pluginsdk.GetLogLevel()
	if lvl != "" {
		parsed, err := zerolog.ParseLevel(lvl)
		if err == nil {
			level = parsed
		} else {
			// Log warning for invalid level (will be logged at info level since logger not yet created)
			// We create a temporary logger to emit the warning
			tempLogger := pluginsdk.NewPluginLogger("azure-public", version, zerolog.InfoLevel, nil)
			tempLogger.Warn().Str("value", lvl).Err(err).Msg("invalid log level, falling back to info")
		}
	}

	// Create logger using SDK utility (outputs JSON to stderr)
	logger := pluginsdk.NewPluginLogger("azure-public", version, level, nil)

	// Log startup
	logger.Info().Msg("plugin started")

	// Validate and determine port.
	port, err := resolveListenPort(logger)
	if err != nil {
		return err
	}

	// Validate optional support policy settings before starting the server.
	policyCfg, err := loadSupportPolicyConfig(os.Getenv)
	if err != nil {
		// Name the bad setting even when the configured level hides errors.
		startupLogger := logger.Level(zerolog.ErrorLevel)
		startupLogger.Error().Err(err).Msg("invalid support policy configuration")
		return err
	}

	// Build Azure pricing client.
	clientConfig := azureclient.DefaultConfig()
	clientConfig.Logger = logger

	client, err := azureclient.NewClient(clientConfig)
	if err != nil {
		logger.Error().Err(err).Msg("failed to create azure pricing client")
		return err
	}

	// Build cache wrapper around Azure pricing client.
	cacheConfig := azureclient.DefaultCacheConfig()
	cacheConfig.Logger = logger
	cacheConfig.TTL = parseCacheTTL(logger)
	logger.Info().Str("cache_ttl", cacheConfig.TTL.String()).Msg("effective cache TTL")
	cachedClient, err := azureclient.NewCachedClient(client, cacheConfig)
	if err != nil {
		client.Close()
		logger.Error().Err(err).Msg("failed to create cached azure pricing client")
		return err
	}
	defer cachedClient.Close()

	// Create plugin instance with logger and cache-aware client.
	azurePlugin := pricing.NewCalculator(logger, cachedClient)
	// Optional. The RPC request cannot carry a billing account id.
	azurePlugin.SetBillingAccountID(os.Getenv("FINFOCUS_BILLING_ACCOUNT_ID"))

	var served pluginsdk.Plugin = azurePlugin
	if policyCfg.enabled {
		served = pricing.NewSupportPolicyPlugin(azurePlugin, policyCfg.severity, policyCfg.horizonDays, nil)
	}

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		logger.Info().Msg("received shutdown signal")
		cancel()
	}()

	err = pluginsdk.Serve(ctx, serveConfig(served, port))
	if err != nil {
		logger.Error().Err(err).Msg("server error")
		return err
	}

	return nil
}

// resolveListenPort reads and validates FINFOCUS_PLUGIN_PORT, falling back to
// pluginsdk.GetPort() (or 0 for an ephemeral port) when unset.
func resolveListenPort(logger zerolog.Logger) (int, error) {
	if portStr := os.Getenv("FINFOCUS_PLUGIN_PORT"); portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil {
			logger.Error().Str("value", portStr).Msg("FINFOCUS_PLUGIN_PORT must be numeric")
			return 0, fmt.Errorf("invalid FINFOCUS_PLUGIN_PORT: %q is not numeric: %w", portStr, err)
		}
		logger.Debug().Int("port", port).Msg("using configured port")
		return port, nil
	}
	port := pluginsdk.GetPort()
	if port > 0 {
		logger.Debug().Int("port", port).Msg("using configured port from fallback env")
	} else {
		logger.Debug().Msg("using ephemeral port")
	}
	return port, nil
}

// serveConfig is the SDK server configuration. Its PluginInfo is the same
// value GetPluginInfo returns, so the name, version, and capabilities agree.
func serveConfig(plugin pluginsdk.Plugin, port int) pluginsdk.ServeConfig {
	info := pricing.PluginInfo()
	if _, ok := plugin.(pluginsdk.PolicySourceProvider); ok {
		info = pricing.SupportPolicyPluginInfo()
	}
	return pluginsdk.ServeConfig{
		Plugin:     plugin,
		Port:       port,
		PluginInfo: info,
	}
}

// parseCacheTTL reads the FINFOCUS_CACHE_TTL environment variable and returns
// the configured cache TTL duration. Returns the default TTL (24h) when the
// variable is unset, empty, negative, or contains an invalid duration string.
// Returns 0 for "0s", which disables caching.
func parseCacheTTL(logger zerolog.Logger) time.Duration {
	defaultTTL := azureclient.DefaultCacheConfig().TTL

	val := os.Getenv("FINFOCUS_CACHE_TTL")
	if val == "" {
		return defaultTTL
	}

	d, err := time.ParseDuration(val)
	if err != nil {
		logger.Warn().Str("value", val).Err(err).Msg("invalid FINFOCUS_CACHE_TTL, using default")
		return defaultTTL
	}

	if d < 0 {
		logger.Warn().Str("value", val).Msg("negative FINFOCUS_CACHE_TTL, using default")
		return defaultTTL
	}

	return d
}
