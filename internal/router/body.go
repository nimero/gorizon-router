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

	"gorizon-router/internal/domain"
)

const (
	maxJSONBody   = 32 << 20
	maxUploadBody = 512 << 20
)

type requestShape struct {
	Model          string
	Stream         bool
	Temperature    *float64
	Size           int64
	Raw            []byte
	ClientPath     string
	ClientProtocol domain.APIProtocol
	UpstreamPath   string
}

// readBody makes the body replayable: JSON stays in memory under a shared byte
// budget, multipart spools to a temp file.
func readBody(r *http.Request, limiter *bodyLimiter) (io.ReadSeeker, requestShape, func(), error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return readMultipart(r)
	}

	data, release, err := readJSONBody(r, limiter)
	if err != nil {
		return nil, requestShape{}, func() {}, err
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
	}, release, nil
}

func readJSONBody(r *http.Request, limiter *bodyLimiter) ([]byte, func(), error) {
	var buf bytes.Buffer
	var acquired int64
	release := func() {
		if acquired > 0 {
			limiter.release(acquired)
			acquired = 0
		}
	}
	if r.ContentLength > maxJSONBody {
		return nil, func() {}, errors.New("request body too large")
	}
	if r.ContentLength > 0 {
		if !limiter.acquire(r.Context(), r.ContentLength) {
			if r.Context().Err() != nil {
				return nil, func() {}, r.Context().Err()
			}
			return nil, func() {}, errServerBusy
		}
		acquired = r.ContentLength
	}
	reader := io.LimitReader(r.Body, maxJSONBody+1)
	chunk := make([]byte, 32<<10)
	var read int64
	for {
		n, err := reader.Read(chunk)
		if n > 0 {
			read += int64(n)
			if limiter != nil && read > acquired {
				delta := read - acquired
				if acquired+delta > limiter.budget() || !limiter.acquire(r.Context(), delta) {
					release()
					if r.Context().Err() != nil {
						return nil, func() {}, r.Context().Err()
					}
					return nil, func() {}, errServerBusy
				}
				acquired += delta
			}
			buf.Write(chunk[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			release()
			return nil, func() {}, fmt.Errorf("read body: %w", err)
		}
	}
	if int64(buf.Len()) > maxJSONBody {
		release()
		return nil, func() {}, errors.New("request body too large")
	}
	return buf.Bytes(), release, nil
}

// multipartBody keeps the spooled upload open across retries. Each attempt
// gets its own section reader, so a transport still draining the previous
// attempt cannot move the next attempt's offset.
type multipartBody struct {
	file *os.File
	size int64
}

func (m *multipartBody) Read(p []byte) (int, error) { return m.file.Read(p) }

func (m *multipartBody) Seek(offset int64, whence int) (int64, error) {
	return m.file.Seek(offset, whence)
}

func (m *multipartBody) section() io.ReadSeeker {
	return io.NewSectionReader(m.file, 0, m.size)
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
	return &multipartBody{file: file, size: size}, requestShape{Model: model, Size: size}, cleanup, nil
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
