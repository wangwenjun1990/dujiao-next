package upstream

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// RequestLog is a sanitized snapshot of one outbound upstream HTTP attempt.
type RequestLog struct {
	RequestID         string
	Method            string
	URL               string
	RequestHeaders    string
	RequestBody       string
	StatusCode        int
	ResponseHeaders   string
	ResponseBody      string
	DurationMS        int64
	Attempt           int
	Error             string
	ConnectionID      uint
	ConnectionName    string
	Protocol          string
	MerchantCardID    uint
	MerchantCardLast4 string

	CreatedAt time.Time
}

type RequestObserver func(RequestLog)

var requestObserver struct {
	sync.RWMutex
	fn RequestObserver
}

// SetRequestObserver installs the process-wide observer used by configured adapters.
func SetRequestObserver(fn RequestObserver) {
	requestObserver.Lock()
	requestObserver.fn = fn
	requestObserver.Unlock()
}

func observeRequest(entry RequestLog) {
	requestObserver.RLock()
	fn := requestObserver.fn
	requestObserver.RUnlock()
	if fn == nil {
		return
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err == nil {
		entry.RequestID = hex.EncodeToString(id[:])
	}
	entry.CreatedAt = time.Now()
	entry.RequestHeaders = safeHeaders(entry.RequestHeaders)
	entry.RequestBody = safeBody(entry.RequestBody)
	entry.ResponseHeaders = safeHeaders(entry.ResponseHeaders)
	entry.ResponseBody = safeBody(entry.ResponseBody)
	if parsed, err := url.Parse(entry.URL); err == nil {
		query := parsed.Query()
		for key := range query {
			lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
			if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key") || strings.Contains(lower, "session") || strings.Contains(lower, "password") {
				query.Set(key, "[REDACTED]")
			}
		}
		parsed.RawQuery = query.Encode()
		entry.URL = parsed.String()
	}
	fn(entry)
}

func safeHeaders(raw string) string {
	var headers http.Header
	if json.Unmarshal([]byte(raw), &headers) != nil {
		return "{}"
	}
	for key := range headers {
		lower := strings.ToLower(key)
		if lower == "authorization" || lower == "x-api-key" || lower == "x-api-secret" || lower == "cookie" || lower == "set-cookie" || lower == "x-signature" {
			headers[key] = []string{"[REDACTED]"}
		}
	}
	b, _ := json.Marshal(headers)
	return string(b)
}

func safeBody(raw string) string {
	if len(raw) > 65536 {
		raw = raw[:65536] + " [truncated]"
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return raw
	}
	redactJSON(value)
	b, err := json.Marshal(value)
	if err != nil {
		return "[unavailable]"
	}
	return string(b)
}

func redactJSON(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
			if strings.Contains(lower, "secret") || strings.Contains(lower, "password") || strings.Contains(lower, "token") || strings.Contains(lower, "apikey") || strings.Contains(lower, "authorization") || strings.Contains(lower, "session") || strings.Contains(lower, "proxy") || strings.Contains(lower, "cvc") || strings.Contains(lower, "cvv") || lower == "card" || lower == "number" {
				item[key] = "[REDACTED]"
			} else {
				redactJSON(child)
			}
		}
	case []any:
		for _, child := range item {
			redactJSON(child)
		}
	}
}
