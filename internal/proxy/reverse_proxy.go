package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/cezarychodun/freellms/internal/modules/models"
)

type ModelSelectorService interface {
	SelectExcluding(groupName string, excludedIDs []int) (models.Model, error)
}

var httpClient = &http.Client{}

var hopByHopHeaders = map[string]struct{}{
	"Connection":          {},
	"Proxy-Connection":    {},
	"Keep-Alive":          {},
	"Proxy-Authenticate":  {},
	"Proxy-Authorization": {},
	"Te":                  {},
	"Trailer":             {},
	"Transfer-Encoding":   {},
	"Upgrade":             {},
}

func NewReverseProxy(targetURL *url.URL, usageRepo UsageRecorder, selector ModelSelectorService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var bodyBytes []byte
		if r.Body != nil && r.Body != http.NoBody {
			var err error
			bodyBytes, err = io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "failed to read request body", http.StatusBadRequest)
				return
			}
		}

		groupName := extractModelFromBody(bodyBytes)

		var blacklist []int
		for {
			model, err := selector.SelectExcluding(groupName, blacklist)
			if err != nil {
				http.Error(w, "no available model", http.StatusServiceUnavailable)
				return
			}

			rewritten := rewriteBody(bodyBytes, model.Name)

			if model.ID > 0 {
				if err := usageRepo.IncrementRequestCount(model.ID); err != nil {
					log.Printf("failed to increment request count for model %s: %v", model.Name, err)
				}
			}

			upstreamReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL.String()+r.URL.RequestURI(), bytes.NewReader(rewritten))
			if err != nil {
				http.Error(w, "failed to create upstream request", http.StatusInternalServerError)
				return
			}
			upstreamReq.Header = copyRequestHeaders(r.Header)
			upstreamReq.ContentLength = int64(len(rewritten))
			upstreamReq.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))

			resp, err := httpClient.Do(upstreamReq)
			if err != nil {
				log.Printf("upstream request failed for model %s: %v", model.Name, err)
				blacklist = append(blacklist, model.ID)
				continue
			}

			if shouldRetryStatus(resp.StatusCode) {
				log.Printf("model %s returned status %d, retrying", model.Name, resp.StatusCode)
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				blacklist = append(blacklist, model.ID)
				continue
			}

			if isEventStream(resp.Header) {
				writeStreamingResponse(w, resp, usageRepo, model.ID)
				return
			}

			respBytes, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				log.Printf("failed to read upstream response for model %s: %v", model.Name, err)
				blacklist = append(blacklist, model.ID)
				continue
			}

			if model.ID > 0 {
				stats := ExtractUsageFromResponse(respBytes)
				RegisterUsage(usageRepo, model.ID, stats)
			}

			copyResponseHeaders(w.Header(), resp.Header, false)
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(respBytes)
			return
		}
	})
}

func writeStreamingResponse(w http.ResponseWriter, resp *http.Response, usageRepo UsageRecorder, modelID int) {
	copyResponseHeaders(w.Header(), resp.Header, true)
	w.WriteHeader(resp.StatusCode)

	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	var captured bytes.Buffer
	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			_, _ = captured.Write(chunk)
			if _, writeErr := w.Write(chunk); writeErr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				log.Printf("failed to read streaming response: %v", readErr)
			}
			break
		}
	}
	_ = resp.Body.Close()

	if modelID > 0 {
		stats := ExtractUsageFromResponse(captured.Bytes())
		RegisterUsage(usageRepo, modelID, stats)
	}
}

func shouldRetryStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests || statusCode >= http.StatusInternalServerError
}

func isEventStream(header http.Header) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(header.Get("Content-Type"))), "text/event-stream")
}

func copyRequestHeaders(src http.Header) http.Header {
	dst := make(http.Header, len(src))
	connectionHeaders := connectionHeaderSet(src)
	for k, vals := range src {
		if isHopByHopHeader(k) || connectionHeaders[strings.ToLower(k)] {
			continue
		}
		dst[k] = append([]string(nil), vals...)
	}
	return dst
}

func copyResponseHeaders(dst, src http.Header, streaming bool) {
	connectionHeaders := connectionHeaderSet(src)
	for k, vals := range src {
		if isHopByHopHeader(k) || connectionHeaders[strings.ToLower(k)] {
			continue
		}
		if streaming && strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func connectionHeaderSet(header http.Header) map[string]bool {
	result := make(map[string]bool)
	for _, value := range header.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			name = strings.ToLower(strings.TrimSpace(name))
			if name != "" {
				result[name] = true
			}
		}
	}
	return result
}

func isHopByHopHeader(name string) bool {
	_, ok := hopByHopHeaders[http.CanonicalHeaderKey(name)]
	return ok
}

func rewriteBody(body []byte, modelName string) []byte {
	if len(body) == 0 {
		return body
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}
	payload = replaceModelValue(payload, modelName)
	out, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return out
}

func extractModelFromBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var payload struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return payload.Model
}
