package main

import (
	"bytes"
	"fmt"
	"io"
)

// BufferedBody prevents body exhaustion on retries.
// The bug: io.Reader body is consumed on first attempt, empty on retry.
// Fix: Buffer body in bytes.Reader which can be rewound.
func NewBufferedBody(body io.Reader) (io.ReadCloser, func() (io.ReadCloser, error)) {
	data, _ := io.ReadAll(body)
	buf := bytes.NewReader(data)
	return io.NopCloser(buf), func() (io.ReadCloser, error) {
		buf.Seek(0, io.SeekStart)
		return io.NopCloser(buf), nil
	}
}

func main() {
	body, getBody := NewBufferedBody(bytes.NewBufferString("hello"))
	b1, _ := io.ReadAll(body)
	fmt.Printf("First read: %s\n", b1)
	body2, _ := getBody()
	b2, _ := io.ReadAll(body2)
	fmt.Printf("Retry read: %s (should be same)\n", b2)
}
