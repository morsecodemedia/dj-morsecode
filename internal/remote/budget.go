package remote

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

var ErrProviderBackoff = errors.New("provider requested a cooldown")

type providerBudget struct {
	slots chan struct{}
	mu    sync.Mutex
	until time.Time
}

var providerBudgets sync.Map

// WithBudget shares concurrency and publisher cooldowns among callers of
// a fixed provider. Stream transfers are intentionally outside this budget.
func WithBudget(client *http.Client, scope string) *http.Client {
	copy := *client
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	budget, _ := providerBudgets.LoadOrStore(scope, &providerBudget{slots: make(chan struct{}, 3)})
	copy.Transport = budgetTransport{transport, budget.(*providerBudget)}
	return &copy
}

type budgetTransport struct {
	upstream http.RoundTripper
	budget   *providerBudget
}

func (t budgetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case t.budget.slots <- struct{}{}:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	release := func() { <-t.budget.slots }
	t.budget.mu.Lock()
	blocked := time.Now().Before(t.budget.until)
	t.budget.mu.Unlock()
	if blocked {
		release()
		return nil, ErrProviderBackoff
	}
	response, err := t.upstream.RoundTrip(req)
	if err != nil {
		release()
		return nil, err
	}
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusServiceUnavailable {
		delay := retryDelay(response.Header.Get("Retry-After"), time.Now())
		if delay > 0 {
			t.budget.mu.Lock()
			until := time.Now().Add(delay)
			if until.After(t.budget.until) {
				t.budget.until = until
			}
			t.budget.mu.Unlock()
		}
	}
	if response.Body == nil {
		release()
	} else {
		response.Body = &budgetBody{ReadCloser: response.Body, release: release}
	}
	return response, nil
}

func (t budgetTransport) CloseIdleConnections() {
	if closer, ok := t.upstream.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func retryDelay(value string, now time.Time) time.Duration {
	if delay, err := strconv.Atoi(value); err == nil && delay > 0 {
		return time.Duration(min(delay, 600)) * time.Second
	}
	if deadline, err := http.ParseTime(value); err == nil && deadline.After(now) {
		return min(deadline.Sub(now), 10*time.Minute)
	}
	if value == "" {
		return 5 * time.Second
	}
	return 0
}

type budgetBody struct {
	io.ReadCloser
	release func()
	once    sync.Once
}

func (b *budgetBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.once.Do(b.release)
	}
	return n, err
}

func (b *budgetBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.release)
	return err
}
