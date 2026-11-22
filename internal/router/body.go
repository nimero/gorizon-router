package router

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
)

const (
	maxJSONBody   = 32 << 20
	maxUploadBody = 512 << 20
)

type requestShape struct {
	Model       string
	Stream      bool
	Temperature *float64
	Size        int64
	Raw         []byte
}

// readBody makes the request body replayable for retries: small JSON bodies
// stay in memory, large multipart uploads spool to a temp file instead of RAM.
func readBody(r *http.Request) (io.ReadSeeker, requestShape, func(), error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return readMultipart(r)
	}

	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody+1))
	if err != nil {
		return nil, requestShape{}, func() {}, fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > maxJSONBody {
		return nil, requestShape{}, func() {}, errors.New("request body too large")
	}

	var meta struct {
		Model       string   `json:"model"`
		Stream      bool     `json:"stream"`
		Temperature *float64 `json:"temperature"`
	}
	// A body that is not JSON is forwarded anyway; the upstream reports it.
	_ = json.Unmarshal(data, &meta)

	return bytes.NewReader(data), requestShape{
		Model:       meta.Model,
		Stream:      meta.Stream,
		Temperature: meta.Temperature,
		Size:        int64(len(data)),
		Raw:         data,
	}, func() {}, nil
}

func readMultipart(r *http.Request) (io.ReadSeeker, requestShape, func(), error) {
	file, err := os.CreateTemp("", "gorizon-upload-*")
	if err != nil {
		return nil, requestShape{}, func() {}, fmt.Errorf("spool upload: %w", err)
	}
	cleanup := func() {
		file.Close()
		os.Remove(file.Name())
	}

	size, err := io.Copy(file, io.LimitReader(r.Body, maxUploadBody+1))
	if err != nil {
		cleanup()
		return nil, requestShape{}, func() {}, fmt.Errorf("spool upload: %w", err)
	}
	if size > maxUploadBody {
		cleanup()
		return nil, requestShape{}, func() {}, errors.New("upload too large")
	}

	model := multipartModel(file, r.Header.Get("Content-Type"))
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, requestShape{}, func() {}, fmt.Errorf("rewind upload: %w", err)
	}
	// The transport closes the request body after every attempt. Keep the file
	// open for the next key or combo fallback; cleanup owns the real Close.
	return struct{ io.ReadSeeker }{file}, requestShape{Model: model, Size: size}, cleanup, nil
}

// multipartModel finds the model field by reading parts, then leaves the
// caller to rewind the file.
func multipartModel(file *os.File, contentType string) string {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		return ""
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	reader := multipart.NewReader(file, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return ""
		}
		if part.FormName() != "model" {
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, 256))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(value))
	}
}
