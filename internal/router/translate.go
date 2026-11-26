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
	if shape.ClientPath == "/v1/responses" {
		return s.translateResponsesRequest(body, shape, provider)
	}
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

// translateResponsesRequest chooses the native Responses endpoint or rewrites
// the body to Chat Completions, optionally continuing into Anthropic.
func (s *Server) translateResponsesRequest(body io.ReadSeeker, shape requestShape, provider domain.Provider) (io.ReadSeeker, requestShape, error) {
	providerProtocol := upstreamProtocol(provider)
	shape.UpstreamPath = ""
	if shape.Raw == nil {
		return body, shape, nil
	}
	if providerProtocol == domain.ProtocolOpenAI && provider.SupportsResponses {
		shape.UpstreamPath = "/v1/responses"
		return body, shape, nil
	}
	translated, err := translate.ResponsesRequestToOpenAI(shape.Raw)
	if err != nil {
		return nil, shape, fmt.Errorf("router: translate responses request: %w", err)
	}
	path := "/v1/chat/completions"
	if providerProtocol == domain.ProtocolAnthropic {
		translated, err = translate.OpenAIRequestToAnthropic(translated)
		if err != nil {
			return nil, shape, fmt.Errorf("router: translate responses request to anthropic: %w", err)
		}
		path = "/v1/messages"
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
		delivery.resp.Body.Close()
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
		body := newTranslatingBody(delivery.takeFirst())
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
	delivery.resp.Body.Close()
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

// translateResponses converts a chat or Anthropic upstream response into the
// Responses wire format. A native Responses upstream passes through.
func (s *Server) translateResponses(delivery *delivery, shape requestShape) error {
	path := delivery.upstreamPath
	if path == "" || path == "/v1/responses" {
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
		delivery.resp.Body.Close()
		translated := translate.ErrorToOpenAI(body, delivery.resp.StatusCode)
		delivery.resp.Body = io.NopCloser(bytes.NewReader(translated))
		delivery.resp.ContentLength = int64(len(translated))
		delivery.resp.Header.Set("Content-Type", "application/json")
		delivery.resp.Header.Set("Content-Length", fmt.Sprint(len(translated)))
		return nil
	}

	if shape.Stream || strings.HasPrefix(delivery.resp.Header.Get("Content-Type"), "text/event-stream") {
		body := newTranslatingBody(delivery.takeFirst())
		responses := translate.NewOpenAIToResponsesStream(body, shape.Model)
		var stream translate.StreamTranslator = responses
		if path == "/v1/messages" {
			stream = translate.Chain(responses, func(w io.Writer) translate.StreamTranslator {
				return translate.NewAnthropicToOpenAIStream(w, shape.Model)
			})
		}
		body.stream = stream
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
	delivery.resp.Body.Close()
	if path == "/v1/messages" {
		body, err = translate.AnthropicResponseToOpenAI(body, shape.Model)
		if err != nil {
			return fmt.Errorf("router: translate anthropic response: %w", err)
		}
	}
	translated, err := translate.OpenAIResponseToResponses(body, shape.Model)
	if err != nil {
		return fmt.Errorf("router: translate responses response: %w", err)
	}
	delivery.resp.Body = io.NopCloser(bytes.NewReader(translated))
	delivery.resp.ContentLength = int64(len(translated))
	delivery.resp.Header.Set("Content-Type", "application/json")
	delivery.resp.Header.Set("Content-Length", fmt.Sprint(len(translated)))
	return nil
}

// takeFirst hands the bytes read for the first-byte guard to the translator.
// Serving them directly puts one untranslated frame in front of the translated
// stream and keeps that frame away from the translator.
func (d *delivery) takeFirst() io.ReadCloser {
	if len(d.first) == 0 {
		return d.resp.Body
	}
	first := d.first
	d.first = nil
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(first), d.resp.Body), d.resp.Body}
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
			// The client already holds a 200 and half a stream. Tell it the
			// upstream died instead of ending the frames mid-sentence.
			if emitErr := b.stream.Error("upstream stream interrupted"); emitErr != nil {
				return 0, emitErr
			}
			if closeErr := b.stream.Close(); closeErr != nil {
				return 0, closeErr
			}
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
