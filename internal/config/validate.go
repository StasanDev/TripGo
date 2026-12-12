package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func (c *Config) validate() error {
	return errors.Join(
		validateLogLevel(c.LogLevel),
		validatePositiveDuration(envShutdownTimeout, c.ShutdownTimeout),
		validatePositiveDuration(envIdempotencyTTL, c.IdempotencyTTL),
		c.Http.validate(),
		c.DB.validate(),
		c.OTel.validate(),
		c.Position.validate(),
		c.Push.validate(),
		c.Broker.validate(),
		c.Grpc.validate(),
	)
}

func (c HttpConfig) validate() error {
	return errors.Join(
		validateAddress(envHTTPAddr, c.Addr, true),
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
		endpointErr = validateAddress(envPushGRPCAddr, c.GrpcAddr, false)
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

func (c GRPCConfig) validate() error {
	return validateAddress(envGRPCAddr, c.Addr, true)
}

func (c OTelConfig) validate() error {
	return errors.Join(
		validateNonEmptyString(envOtelServiceName, c.ServiceName),
		validateNonEmptyString(envOtelExporterEndpoint, c.ExporterEndpoint),
		validateNonEmptyString(envOtelExporterProtocol, c.ExporterProtocol),
		validateNonEmptyString(envOtelResourceAttributes, c.ResourceAttributes),
		validateNonEmptyString(envOtelTracesSampler, c.TracesSampler),
	)
}

var topicName = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,249}$`)

func (c BrokerConfig) validate() error {
	errs := []error{
		validatePositiveDuration(envBrokerBatchTimeout, c.BatchTimeout),
		validatePositiveDuration(envBrokerRecoveryDelay, c.RecoveryDelay),
		validatePositiveDuration(envBrokerLagTimeout, c.LagTimeout),
	}
	if c.RequestTimeout < time.Second {
		errs = append(errs, fmt.Errorf("%s must be at least 1s for Kafka delivery", envBrokerRequestTimeout))
	}
	for _, address := range c.Addresses() {
		if err := validateAddress(envBrokerBrokers, address, false); err != nil {
			errs = append(errs, err)
			break
		}
	}
	topics := []struct{ name, value string }{
		{envTripEventsTopic, c.TripEventsTopic},
		{envTripCommandsTopic, c.TripCommandsTopic},
		{envTripCommandsDLQTopic, c.TripCommandsDLQTopic},
	}
	seen := make(map[string]string)
	for _, topic := range topics {
		if !topicName.MatchString(topic.value) || topic.value == "." || topic.value == ".." {
			errs = append(errs, fmt.Errorf("%s must be a valid Kafka topic name", topic.name))
			continue
		}
		if prev, ok := seen[topic.value]; ok {
			errs = append(errs, fmt.Errorf("%s and %s must name different topics", prev, topic.name))
		}
		seen[topic.value] = topic.name
	}
	if strings.TrimSpace(c.ConsumerGroup) == "" || c.ConsumerGroup != strings.TrimSpace(c.ConsumerGroup) {
		errs = append(errs, fmt.Errorf("%s must be non-empty without surrounding whitespace", envConsumerGroup))
	}
	if c.DLQMaxBytes < 2048 || c.DLQMaxBytes > 100<<20 {
		errs = append(errs, fmt.Errorf("%s must be between 2048 bytes and 100 MiB", envDLQMaxBytes))
	}
	return errors.Join(errs...)
}

func (c BrokerConfig) Addresses() []string {
	addresses := strings.Split(c.BrokerBrokers, ",")
	for i := range addresses {
		addresses[i] = strings.TrimSpace(addresses[i])
	}
	return addresses
}

func validateAddress(name, address string, listen bool) error {
	host, port, err := net.SplitHostPort(address)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || (!listen && host == "") ||
		strings.IndexFunc(host, unicode.IsSpace) >= 0 || strings.ContainsAny(host, "/@?#") {
		return fmt.Errorf("%s must be a host:port address with a port in 1–65535", name)
	}
	return nil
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
