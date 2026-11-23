package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/translate"
)

const maxTranslateBody = 32 << 20

func protocolForPath(path string) domain.APIProtocol {
	if path == "/v1/messages" {
		return domain.ProtocolAnthropic
	}
	return domain.ProtocolOpenAI
}

func upstreamPath(clientPath string, shape requestShape) string {
	if shape.UpstreamPath != "" {
		return shape.UpstreamPath
	}
	return clientPath
}

func upstreamProtocol(provider domain.Provider) domain.APIProtocol {
	if provider.APIProtocol == "" {
		return domain.DefaultAPIProtocol(provider.Type)
	}
	return provider.APIProtocol
}

// translateRequest rewrites the body and the upstream path when the client
// protocol and the provider protocol differ. It runs before model policy and
// provider compat, which both expect the provider's own shape.
func (s *Server) translateRequest(body io.ReadSeeker, shape requestShape, provider domain.Provider) (io.ReadSeeker, requestShape, error) {
	clientProtocol := shape.ClientProtocol
	if clientProtocol == "" {
		clientProtocol = domain.ProtocolOpenAI
	}
	providerProtocol := upstreamProtocol(provider)
	shape.UpstreamPath = ""
	if clientProtocol == providerProtocol || shape.Raw == nil {
		return body, shape, nil
	}
	if shape.Model == "" {
		return body, shape, &translate.UnsupportedError{
			Feature: "model",
			Reason:  "protocol translation needs a model name",
		}
	}

	var (
		translated []byte
		path       string
		err        error
	)
	switch {
	case clientProtocol == domain.ProtocolOpenAI && providerProtocol == domain.ProtocolAnthropic:
		if shape.ClientPath != "/v1/chat/completions" {
			return body, shape, nil
		}
		translated, err = translate.OpenAIRequestToAnthropic(shape.Raw)
		path = "/v1/messages"
	case clientProtocol == domain.ProtocolAnthropic && providerProtocol == domain.ProtocolOpenAI:
		if shape.ClientPath != "/v1/messages" {
			return body, shape, nil
		}
		translated, err = translate.AnthropicRequestToOpenAI(shape.Raw)
		path = "/v1/chat/completions"
	default:
		return body, shape, nil
	}
	if err != nil {
		return nil, shape, fmt.Errorf("router: translate request: %w", err)
	}
	shape.Raw = translated
	shape.Size = int64(len(translated))
	shape.UpstreamPath = path
	return bytes.NewReader(translated), shape, nil
}

// translateResponse rewrites a non-streaming body or wraps a stream in a
// translator. The client protocol comes from the original request path.
func (s *Server) translateResponse(delivery *delivery, shape requestShape) error {
	clientProtocol := shape.ClientProtocol
	providerProtocol := delivery.upstreamProtocol
	if clientProtocol == "" || clientProtocol == providerProtocol {
		return nil
	}
	if delivery.resp.StatusCode >= http.StatusBadRequest {
		body, err := io.ReadAll(io.LimitReader(delivery.resp.Body, maxTranslateBody+1))
		if err != nil {
			return fmt.Errorf("router: read upstream error: %w", err)
		}
		if len(body) > maxTranslateBody {
			body = body[:maxTranslateBody]
		}
		var translated []byte
		if clientProtocol == domain.ProtocolAnthropic {
			translated = translate.ErrorToAnthropic(body, delivery.resp.StatusCode)
		} else {
			translated = translate.ErrorToOpenAI(body, delivery.resp.StatusCode)
		}
		delivery.resp.Body = io.NopCloser(bytes.NewReader(translated))
		delivery.resp.ContentLength = int64(len(translated))
		delivery.resp.Header.Set("Content-Type", "application/json")
		delivery.resp.Header.Set("Content-Length", fmt.Sprint(len(translated)))
		return nil
	}

	if shape.Stream || strings.HasPrefix(delivery.resp.Header.Get("Content-Type"), "text/event-stream") {
		body := newTranslatingBody(delivery.resp.Body)
		var translator translate.StreamTranslator
		if providerProtocol == domain.ProtocolAnthropic {
			translator = translate.NewAnthropicToOpenAIStream(body, shape.Model)
		} else {
			translator = translate.NewOpenAIToAnthropicStream(body, shape.Model)
		}
		if setter, ok := translator.(interface{ SetIncludeUsage(bool) }); ok {
			setter.SetIncludeUsage(streamIncludesUsage(shape.Raw))
		}
		body.stream = translator
		delivery.resp.Body = body
		delivery.usage = body.Usage
		delivery.resp.ContentLength = -1
		delivery.resp.Header.Del("Content-Length")
		delivery.resp.Header.Set("Content-Type", "text/event-stream")
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(delivery.resp.Body, maxTranslateBody+1))
	if err != nil {
		return fmt.Errorf("router: read upstream response: %w", err)
	}
	if len(body) > maxTranslateBody {
		return fmt.Errorf("router: upstream response is larger than %d bytes and cannot be translated", maxTranslateBody)
	}
	var translated []byte
	if clientProtocol == domain.ProtocolAnthropic {
		translated, err = translate.OpenAIResponseToAnthropic(body, shape.Model)
	} else {
		translated, err = translate.AnthropicResponseToOpenAI(body, shape.Model)
	}
	if err != nil {
		return fmt.Errorf("router: translate response: %w", err)
	}
	delivery.resp.Body = io.NopCloser(bytes.NewReader(translated))
	delivery.resp.ContentLength = int64(len(translated))
	delivery.resp.Header.Set("Content-Type", "application/json")
	delivery.resp.Header.Set("Content-Length", fmt.Sprint(len(translated)))
	return nil
}

func streamIncludesUsage(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var payload struct {
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	return payload.StreamOptions.IncludeUsage
}

// translatingBody feeds upstream bytes through a translator and serves the
// translated SSE frames. It keeps streaming: one upstream read at a time.
type translatingBody struct {
	src     io.ReadCloser
	stream  translate.StreamTranslator
	out     bytes.Buffer
	chunk   []byte
	eof     bool
	closeDo bool
}

func newTranslatingBody(src io.ReadCloser) *translatingBody {
	return &translatingBody{src: src, chunk: make([]byte, 32<<10)}
}

// Write collects translated SSE frames for the next Read call.
func (b *translatingBody) Write(p []byte) (int, error) { return b.out.Write(p) }

func (b *translatingBody) Read(p []byte) (int, error) {
	for b.out.Len() == 0 {
		if b.eof {
			return 0, io.EOF
		}
		n, err := b.src.Read(b.chunk)
		if n > 0 {
			if _, writeErr := b.stream.Write(b.chunk[:n]); writeErr != nil {
				return 0, writeErr
			}
		}
		switch {
		case err == io.EOF:
			b.eof = true
			if closeErr := b.stream.Close(); closeErr != nil {
				return 0, closeErr
			}
		case err != nil:
			b.eof = true
			return 0, err
		}
	}
	return b.out.Read(p)
}

func (b *translatingBody) Close() error {
	if b.closeDo {
		return nil
	}
	b.closeDo = true
	return b.src.Close()
}

func (b *translatingBody) Usage() (int64, int64) { return b.stream.Usage() }
