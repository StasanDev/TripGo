package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	kind = "REQUEST_POSITION"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
	transport  *http.Transport
}

func NewClient(baseURL string, requestTimeout time.Duration, tracerProvider trace.TracerProvider) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Client{
		baseURL:   baseURL,
		transport: transport,
		httpClient: &http.Client{
			Timeout: requestTimeout,
			Transport: otelhttp.NewTransport(transport,
				otelhttp.WithTracerProvider(tracerProvider),
				otelhttp.WithMeterProvider(noop.NewMeterProvider()),
				otelhttp.WithPropagators(propagation.TraceContext{}),
			),
		},
	}
}

func (c *Client) CloseIdleConnections() {
	c.transport.CloseIdleConnections()
}

func (c *Client) RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error {
	body, err := json.Marshal(map[string]any{
		"request_id":   uuid.NewString(),
		"recipient_id": driverID.String(),
		"kind":         kind,
		"data": map[string]string{
			"trip_id": tripID.String(),
		},
	})
	if err != nil {
		return fmt.Errorf("encode position request: %w", err)
	}

	endpoint, err := url.JoinPath(c.baseURL, "api", "v1", "push")
	if err != nil {
		return fmt.Errorf("build push service URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create position request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send position request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	return checkStatus(resp.StatusCode)
}

func checkStatus(status int) error {
	switch {
	case status == http.StatusAccepted:
		return nil
	case status >= http.StatusBadRequest && status < http.StatusInternalServerError:
		return fmt.Errorf("push service rejected position request: HTTP %d", status)
	case status >= http.StatusInternalServerError && status < 600:
		return fmt.Errorf("push service failed to process position request: HTTP %d", status)
	default:
		return fmt.Errorf("unexpected push service response: HTTP %d", status)
	}
}
