package fix

import (
    "bytes"
    "io"
)

// FixRequestBodyExhaustion buffers the request body so it can be
// re-read on HTTP retries. io.ReadAll consumes the body once,
// so we store it in a bytes.Reader for replay.
func BufferBody(body io.ReadCloser) (*bytes.Reader, error) {
    data, err := io.ReadAll(body)
    body.Close()
    if err != nil {
        return nil, err
    }
    return bytes.NewReader(data), nil
}
