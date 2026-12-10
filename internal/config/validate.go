package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (c *Config) validate() error {
	return errors.Join(
		validateLogLevel(c.LogLevel),
		validatePositiveDuration(envShutdownTimeout, c.ShutdownTimeout),
		validatePositiveDuration(envIdempotencyTTL, c.IdempotencyTTL),
		c.Http.validate(),
		c.DB.validate(),
		c.Position.validate(),
		c.Push.validate(),
		c.Broker.validate(),
	)
}

func (c BrokerConfig) validate() error {
	if c.TripCommandsTopic == c.TripCommandsDLQTopic {
		return fmt.Errorf("%s and %s must name different topics", envTripCommandsTopic, envTripCommandsDLQTopic)
	}
	return nil
}

func (c HttpConfig) validate() error {
	return errors.Join(
		validateNonEmptyString(envHTTPAddr, c.Addr),
		validatePositiveDuration(envHTTPReadTimeout, c.ReadTimeout),
		validatePositiveDuration(envHTTPReadHeaderTimeout, c.ReadHeaderTimeout),
		validatePositiveDuration(envHTTPWriteTimeout, c.WriteTimeout),
		validatePositiveDuration(envHTTPIdleTimeout, c.IdleTimeout),
	)
}

func (c DBConfig) validate() error {
	var connsRangeErr error
	if c.MaxConns < c.MinConns {
		connsRangeErr = fmt.Errorf("%s must not exceed %s", envDatabaseMinConns, envDatabaseMaxConns)
	}

	return errors.Join(
		validateNonEmptyString(envDatabaseURL, c.Url),
		validatePositiveInt(envDatabaseMaxConns, int(c.MaxConns)),
		validatePositiveInt(envDatabaseMinConns, int(c.MinConns)),
		connsRangeErr,
		validatePositiveDuration(envDatabaseConnectTimeout, c.ConnectTimeout),
		validatePositiveDuration(envDatabaseQueryTimeout, c.QueryTimeout),
		validatePositiveDuration(envDatabaseMaxConnLifetime, c.MaxConnLifetime),
	)
}

func (c PositionConfig) validate() error {
	return errors.Join(
		validatePositiveDuration(envPositionCheckInterval, c.CheckInterval),
		validatePositiveDuration(envPositionStaleAfter, c.StaleAfter),
		validatePositiveInt(envPositionWorkers, c.Workers),
		validatePositiveInt(envPositionQueueSize, c.QueueSize),
		validatePositiveInt(envPositionScanBatchSize, c.ScanBatchSize),
	)
}

func (c PushConfig) validate() error {
	var endpointErr error
	switch c.Transport {
	case PushTransportGRPC:
		host, port, err := net.SplitHostPort(c.GrpcAddr)
		portNumber, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || strings.TrimSpace(host) == "" || portErr != nil || portNumber == 0 {
			endpointErr = fmt.Errorf("%s must be a host:port address with a port in 1–65535", envPushGRPCAddr)
		}
	case PushTransportHTTP:
		endpoint, err := url.Parse(c.HttpUrl)
		if err != nil || endpoint.Hostname() == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
			endpointErr = fmt.Errorf("%s must be set to an absolute HTTP or HTTPS URL", envPushHTTPURL)
		}
	default:
		endpointErr = fmt.Errorf("%s must be %q or %q", envPushTransport, PushTransportGRPC, PushTransportHTTP)
	}
	return errors.Join(endpointErr, validatePositiveDuration(envPushRequestTimeout, c.RequestTimeout))
}

func validateLogLevel(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("%s must be one of: debug, info, warn, error", envLogLevel)
	}
}

func validateNonEmptyString(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s must not be empty", name)
	}

	return nil
}

func validatePositiveDuration(name string, value time.Duration) error {
	if value <= 0 {
		return fmt.Errorf("%s must be positive", name)
	}

	return nil
}

func validatePositiveInt(name string, value int) error {
	if value <= 0 {
		return fmt.Errorf("%s must be positive", name)
	}
	return nil
}
