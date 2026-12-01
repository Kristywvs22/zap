package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// Client is an HTTP client with retry support
type Client struct {
	httpClient *http.Client
	retryCount int
	retryWait  time.Duration
}

// Option configures the Client
type Option func(*Client)

// WithRetries sets the number of retry attempts
func WithRetries(count int) Option {
	return func(c *Client) {
		c.retryCount = count
	}
}

// WithRetryWait sets the wait time between retries
func WithRetryWait(wait time.Duration) Option {
	return func(c *Client) {
		c.retryWait = wait
	}
}

// NewClient creates a new HTTP client with retry support
func NewClient(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		retryCount: 3,
		retryWait:  100 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Do executes an HTTP request with retry logic
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	// Prepare body for retries if needed
	if err := c.prepareBodyForRetry(req); err != nil {
		return nil, err
	}

	var lastErr error
	for attempt := 0; attempt <= c.retryCount; attempt++ {
		if attempt > 0 {
			// Reset body for retry
			if err := c.resetBody(req); err != nil {
				return nil, err
			}
			time.Sleep(c.retryWait)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if c.isRetryableError(err) {
				continue
			}
			return nil, err
		}

		if c.isRetryableStatus(resp.StatusCode) {
			resp.Body.Close()
			lastErr = fmt.Errorf("retryable status: %d", resp.StatusCode)
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// prepareBodyForRetry ensures the request body can be read multiple times
func (c *Client) prepareBodyForRetry(req *http.Request) error {
	if req.Body == nil {
		return nil
	}

	// If GetBody is already set (e.g., for bytes.Buffer, bytes.Reader, strings.Reader),
	// we don't need to do anything
	if req.GetBody != nil {
		return nil
	}

	// If retries are disabled, no need to buffer
	if c.retryCount == 0 {
		return nil
	}

	// Check if body is seekable (can be rewound)
	if seeker, ok := req.Body.(io.Seeker); ok {
		// Set GetBody to rewind the seeker
		req.GetBody = func() (io.ReadCloser, error) {
			_, err := seeker.Seek(0, io.SeekStart)
			if err != nil {
				return nil, err
			}
			return req.Body, nil
		}
		return nil
	}

	// Buffer the body into memory for retries
	buf, err := io.ReadAll(req.Body)
	if err != nil {
		return fmt.Errorf("failed to read request body: %w", err)
	}
	req.Body.Close()

	// Create a new reader from the buffer
	req.Body = io.NopCloser(bytes.NewReader(buf))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(buf)), nil
	}

	return nil
}

// resetBody resets the request body for a retry attempt
func (c *Client) resetBody(req *http.Request) error {
	if req.GetBody == nil {
		return errors.New("cannot reset body: GetBody is not set")
	}
	newBody, err := req.GetBody()
	if err != nil {
		return fmt.Errorf("failed to get body for retry: %w", err)
	}
	req.Body = newBody
	return nil
}

// isRetryableError checks if an error is retryable
func (c *Client) isRetryableError(err error) bool {
	var netErr interface{ Temporary() bool }
	if errors.As(err, &netErr) {
		return netErr.Temporary()
	}
	// Timeout errors are retryable
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	return false
}

// isRetryableStatus checks if an HTTP status code is retryable
func (c *Client) isRetryableStatus(statusCode int) bool {
	return statusCode == http.StatusServiceUnavailable ||
		statusCode == http.StatusGatewayTimeout ||
		statusCode == http.StatusTooManyRequests ||
		statusCode >= 500
}

func main() {
	fmt.Println("Hello, Bounty Hunter!")
	
	// Demo usage
	client := NewClient(WithRetries(3), WithRetryWait(50*time.Millisecond))
	
	// Test with strings.Reader (has GetBody automatically)
	req1, _ := http.NewRequest("POST", "http://example.com", strings.NewReader("test body"))
	resp1, err := client.Do(req1)
	if err != nil {
		fmt.Printf("Request 1 error: %v\n", err)
	} else {
		resp1.Body.Close()
		fmt.Printf("Request 1 status: %d\n", resp1.StatusCode)
	}
	
	// Test with custom io.Reader (no GetBody)
	customReader := &customReader{data: []byte("custom body")}
	req2, _ := http.NewRequest("POST", "http://example.com", customReader)
	resp2, err := client.Do(req2)
	if err != nil {
		fmt.Printf("Request 2 error: %v\n", err)
	} else {
		resp2.Body.Close()
		fmt.Printf("Request 2 status: %d\n", resp2.StatusCode)
	}
}

// customReader implements only io.Reader (not io.Seeker)
type customReader struct {
	data []byte
	pos  int
}

func (r *customReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
