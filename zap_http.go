package zap

import (
	"bytes"
	"io"
	"net/http"
)

func LogRequestBody(req *http.Request) error {
	if req.Body == nil {
		return nil
	}
	bodyBytes, err := io.ReadAll(req.Body)
	if err != nil {
		return err
	}
	req.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
	return nil
}
