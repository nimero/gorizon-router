package currency

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

type itemCapture struct {
	depth  int
	attrs  map[string]string
	child  string
	text   strings.Builder
	values map[string]string
}

// ParseXMLRates extracts source-base rates from a CBR-like or ECB-like XML
// document.
func ParseXMLRates(body []byte, cfg SyncConfig) (string, map[string]float64, error) {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return &asciiSanitizer{reader: input}, nil
	}
	var captures []*itemCapture
	var items []map[string]string
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, fmt.Errorf("currency: parse xml: %w", err)
		}
		switch typed := token.(type) {
		case xml.StartElement:
			depth++
			attrs := make(map[string]string, len(typed.Attr))
			for _, attr := range typed.Attr {
				attrs[attr.Name.Local] = attr.Value
			}
			if typed.Name.Local == cfg.Item {
				captures = append(captures, &itemCapture{
					depth: depth, attrs: attrs, values: map[string]string{},
				})
			} else {
				for _, capture := range captures {
					if depth == capture.depth+1 {
						capture.child = typed.Name.Local
						capture.text.Reset()
					}
				}
			}
		case xml.CharData:
			for _, capture := range captures {
				if depth == capture.depth+1 && capture.child != "" {
					capture.text.Write(typed)
				}
			}
		case xml.EndElement:
			for _, capture := range captures {
				if depth == capture.depth+1 && capture.child != "" {
					capture.values[capture.child] = strings.TrimSpace(capture.text.String())
					capture.child = ""
				}
			}
			for i := len(captures) - 1; i >= 0; i-- {
				capture := captures[i]
				if capture.depth == depth {
					items = append(items, mergeCapture(capture))
					captures = append(captures[:i], captures[i+1:]...)
				}
			}
			depth--
		}
	}
	if len(items) == 0 {
		return "", nil, fmt.Errorf("currency: xml source has no %q items", cfg.Item)
	}
	rates := map[string]float64{}
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(itemValue(item, cfg.Code)))
		if code == "" || code == cfg.Base {
			continue
		}
		rate, ok := parseXMLRate(itemValue(item, cfg.Rate))
		if !ok || rate <= 0 {
			continue
		}
		nominal := 1.0
		if cfg.Nominal != "" {
			if value, ok := parseXMLRate(itemValue(item, cfg.Nominal)); ok && value > 0 {
				nominal = value
			}
		}
		if cfg.Direction == "unit_per_base" {
			rates[code] = nominal / rate
		} else {
			rates[code] = rate / nominal
		}
	}
	if len(rates) == 0 {
		return "", nil, fmt.Errorf("currency: xml source has no usable rates")
	}
	rates[strings.ToUpper(cfg.Base)] = 1
	return strings.ToUpper(cfg.Base), rates, nil
}

func mergeCapture(capture *itemCapture) map[string]string {
	values := make(map[string]string, len(capture.attrs)+len(capture.values))
	for name, value := range capture.attrs {
		values["@"+name] = value
	}
	for name, value := range capture.values {
		values[name] = value
	}
	return values
}

func itemValue(item map[string]string, name string) string {
	name = strings.TrimSpace(name)
	if strings.HasPrefix(name, "@") {
		return item[name]
	}
	return item[name]
}

func parseXMLRate(raw string) (float64, bool) {
	text := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	if strings.Contains(text, ",") && !strings.Contains(text, ".") {
		text = strings.Replace(text, ",", ".", 1)
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

type asciiSanitizer struct {
	reader io.Reader
}

func (s *asciiSanitizer) Read(p []byte) (int, error) {
	n, err := s.reader.Read(p)
	for i := 0; i < n; i++ {
		if p[i] >= 0x80 {
			p[i] = '?'
		}
	}
	return n, err
}
