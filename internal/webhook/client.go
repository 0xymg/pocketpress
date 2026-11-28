package webhook

import (
	"net/http"
	"time"
)

// deliveryTimeout bounds the entire request, including reading its response.
const deliveryTimeout = 10 * time.Second

// NewDeliveryClient builds the delivery client. Validate at send time as well
// as save time: a database created in development may contain URLs that are
// unsafe when the same instance is later started in production.
func NewDeliveryClient(production bool) *http.Client {
	return &http.Client{
		Transport: &deliveryTransport{
			base:       newDeliveryTransport(production, nil),
			production: production,
		},
		Timeout:       deliveryTimeout,
		CheckRedirect: stopDeliveryRedirect,
	}
}

// Signed payloads belong only to the configured endpoint. Return the 3xx
// response to the worker so it records a failed attempt and applies retries,
// rather than forwarding the body or signature to a different destination.
func stopDeliveryRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

type deliveryTransport struct {
	base       http.RoundTripper
	production bool
}

func (t *deliveryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := ValidateWebhookURL(req.URL.String(), t.production); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func (t *deliveryTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}
