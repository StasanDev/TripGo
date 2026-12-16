package config

import (
	"fmt"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	LogLevel        string         `env:"LOG_LEVEL" env-required:"true"`
	ShutdownTimeout time.Duration  `env:"SHUTDOWN_TIMEOUT" env-required:"true"`
	IdempotencyTTL  time.Duration  `env:"IDEMPOTENCY_TTL" env-default:"24h"`
	Http            HttpConfig     `env-prefix:"HTTP_"`
	DB              DBConfig       `env-prefix:"DATABASE_"`
	OTel            OTelConfig     `env-prefix:"OTEL_"`
	Position        PositionConfig `env-prefix:"POSITION_"`
	Push            PushConfig     `env-prefix:"PUSH_"`
	Grpc            GRPCConfig     `env-prefix:"GRPC_"`
	Broker          BrokerConfig
}

type HttpConfig struct {
	Addr              string        `env:"ADDR" env-required:"true"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT" env-default:"30s"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" env-default:"5s"`
	WriteTimeout      time.Duration `env:"WRITE_TIMEOUT" env-default:"30s"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT" env-default:"60s"`
}

type DBConfig struct {
	Url             string        `env:"URL" env-required:"true"`
	MaxConns        int32         `env:"MAX_CONNS" env-required:"true"`
	MinConns        int32         `env:"MIN_CONNS" env-required:"true"`
	ConnectTimeout  time.Duration `env:"CONNECT_TIMEOUT" env-required:"true"`
	QueryTimeout    time.Duration `env:"QUERY_TIMEOUT" env-required:"true"`
	MaxConnLifetime time.Duration `env:"MAX_CONN_LIFETIME" env-required:"true"`
}

type OTelConfig struct {
	ServiceName        string `env:"SERVICE_NAME" env-required:"true"`
	ExporterEndpoint   string `env:"EXPORTER_OTLP_ENDPOINT" env-required:"true"`
	ExporterProtocol   string `env:"EXPORTER_OTLP_PROTOCOL" env-required:"true"`
	ResourceAttributes string `env:"RESOURCE_ATTRIBUTES" env-required:"true"`
	TracesSampler      string `env:"TRACES_SAMPLER" env-required:"true"`
}

type PositionConfig struct {
	CheckInterval time.Duration `env:"CHECK_INTERVAL" env-default:"30s"`
	StaleAfter    time.Duration `env:"STALE_AFTER" env-default:"60s"`
	Workers       int           `env:"WORKERS" env-default:"4"`
	QueueSize     int           `env:"QUEUE_SIZE" env-default:"100"`
	ScanBatchSize int           `env:"SCAN_BATCH_SIZE" env-default:"100"`
}

const (
	PushTransportGRPC = "grpc"
	PushTransportHTTP = "http"
)

type PushConfig struct {
	Transport      string        `env:"TRANSPORT" env-default:"grpc"`
	HttpUrl        string        `env:"HTTP_URL"`
	GrpcAddr       string        `env:"GRPC_ADDR"`
	RequestTimeout time.Duration `env:"REQUEST_TIMEOUT" env-default:"1s"`
}

type GRPCConfig struct {
	Addr string `env:"ADDR" env-required:"true"`
}

type BrokerConfig struct {
	BrokerBrokers        string        `env:"BROKER_BROKERS" env-required:"true"`
	TripEventsTopic      string        `env:"TRIP_EVENTS_TOPIC" env-required:"true"`
	TripCommandsTopic    string        `env:"TRIP_COMMANDS_TOPIC" env-required:"true"`
	TripCommandsDLQTopic string        `env:"TRIP_COMMANDS_DLQ_TOPIC" env-required:"true"`
	ConsumerGroup        string        `env:"CONSUMER_GROUP" env-required:"true"`
	DLQMaxBytes          int32         `env:"TRIP_COMMANDS_DLQ_MAX_BYTES" env-default:"2097152"`
	RequestTimeout       time.Duration `env:"BROKER_REQUEST_TIMEOUT" env-default:"3s"`
	BatchTimeout         time.Duration `env:"CONSUMER_BATCH_TIMEOUT" env-default:"40s"`
	RecoveryDelay        time.Duration `env:"BROKER_RECOVERY_DELAY" env-default:"1s"`
	LagTimeout           time.Duration `env:"CONSUMER_LAG_TIMEOUT" env-default:"2s"`
}

func LoadConfig() (*Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return &cfg, nil
}
