package openapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi2conv"
	"github.com/getkin/kin-openapi/openapi3"
	"gopkg.in/yaml.v3"
)

const (
	ErrCodeSpecNotFound          = "SPEC_NOT_FOUND"
	ErrCodeOperationNotFound     = "OPERATION_NOT_FOUND"
	ErrCodeUnsupportedContent    = "UNSUPPORTED_CONTENT_TYPE"
	ErrCodeInvalidSpec           = "INVALID_SPEC"
	ErrCodeMissingRequestBody    = "MISSING_REQUEST_BODY"
	ErrCodeUnsupportedSpecFormat = "UNSUPPORTED_SPEC_FORMAT"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return e.Message
}

func IsCode(err error, code string) bool {
	var oe *Error
	if errors.As(err, &oe) {
		return oe.Code == code
	}
	return false
}

type Spec struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Version    string      `json:"version"`
	Title      string      `json:"title"`
	Raw        []byte      `json:"-"`
	Doc        *openapi3.T `json:"-"`
	Operations []Operation `json:"operations"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type Operation struct {
	OperationID       string   `json:"operationId"`
	Method            string   `json:"method"`
	Path              string   `json:"path"`
	ContentTypes      []string `json:"contentTypes"`
	HasJSONBody       bool     `json:"hasJsonBody"`
	JSONSupportReason string   `json:"jsonSupportReason,omitempty"`
}

type cachedSpec struct {
	spec      *Spec
	expiresAt time.Time
}

type Manager struct {
	mu   sync.RWMutex
	ttl  time.Duration
	spec map[string]*cachedSpec
}

func NewManager(ttl time.Duration) *Manager {
	return &Manager{ttl: ttl, spec: make(map[string]*cachedSpec)}
}

func (m *Manager) PutFromBytes(name string, raw []byte) (*Spec, error) {
	doc, version, err := normalize(raw)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(context.Background()); err != nil {
		return nil, &Error{Code: ErrCodeInvalidSpec, Message: fmt.Sprintf("spec validation failed: %v", err)}
	}

	id := specID(raw)
	sp := &Spec{
		ID:         id,
		Name:       strings.TrimSpace(name),
		Version:    version,
		Title:      doc.Info.Title,
		Raw:        append([]byte(nil), raw...),
		Doc:        doc,
		Operations: listOperations(doc),
		CreatedAt:  time.Now().UTC(),
	}
	if sp.Name == "" {
		sp.Name = sp.Title
	}
	if sp.Name == "" {
		sp.Name = "Imported Spec"
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.spec[id] = &cachedSpec{spec: sp, expiresAt: time.Now().Add(m.ttl)}
	return sp, nil
}

func (m *Manager) Get(id string) (*Spec, bool) {
	m.mu.RLock()
	entry, ok := m.spec[id]
	m.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		m.mu.Lock()
		delete(m.spec, id)
		m.mu.Unlock()
		return nil, false
	}
	return entry.spec, true
}

func (m *Manager) ResolveRequestSchema(specID, operationID, method, path, contentType string) (*Spec, *Operation, *openapi3.SchemaRef, error) {
	sp, ok := m.Get(specID)
	if !ok {
		return nil, nil, nil, &Error{Code: ErrCodeSpecNotFound, Message: "spec not found or expired"}
	}

	opMeta, op, err := findOperation(sp, operationID, method, path)
	if err != nil {
		return nil, nil, nil, err
	}
	if op.RequestBody == nil || op.RequestBody.Value == nil {
		return sp, &opMeta, nil, &Error{Code: ErrCodeMissingRequestBody, Message: "operation has no request body"}
	}

	content := op.RequestBody.Value.Content
	if len(content) == 0 {
		return sp, &opMeta, nil, &Error{Code: ErrCodeMissingRequestBody, Message: "request body has no content"}
	}
	if contentType == "" {
		contentType = "application/json"
	}
	if !isJSONMediaType(contentType) {
		return sp, &opMeta, nil, &Error{Code: ErrCodeUnsupportedContent, Message: "UNSUPPORTED_CONTENT_TYPE"}
	}

	media, _, ok := pickBestMediaType(content, contentType)
	if !ok {
		if xmlOnly(content) {
			return sp, &opMeta, nil, &Error{Code: ErrCodeUnsupportedContent, Message: "UNSUPPORTED_CONTENT_TYPE"}
		}
		return sp, &opMeta, nil, &Error{Code: ErrCodeUnsupportedContent, Message: "UNSUPPORTED_CONTENT_TYPE"}
	}
	if media == nil || media.Schema == nil {
		return sp, &opMeta, nil, &Error{Code: ErrCodeMissingRequestBody, Message: "json request schema not found"}
	}
	return sp, &opMeta, media.Schema, nil
}

func findOperation(sp *Spec, operationID, method, path string) (Operation, *openapi3.Operation, error) {
	if operationID != "" {
		for _, op := range sp.Operations {
			if op.OperationID == operationID {
				found := operationFor(sp.Doc, op.Path, op.Method)
				if found != nil {
					return op, found, nil
				}
			}
		}
	}
	if method != "" && path != "" {
		method = strings.ToUpper(method)
		for _, op := range sp.Operations {
			if strings.EqualFold(op.Method, method) && op.Path == path {
				found := operationFor(sp.Doc, op.Path, op.Method)
				if found != nil {
					return op, found, nil
				}
			}
		}
	}
	return Operation{}, nil, &Error{Code: ErrCodeOperationNotFound, Message: "operation not found"}
}

func operationFor(doc *openapi3.T, path, method string) *openapi3.Operation {
	item := doc.Paths.Find(path)
	if item == nil {
		return nil
	}
	switch strings.ToUpper(method) {
	case "GET":
		return item.Get
	case "POST":
		return item.Post
	case "PUT":
		return item.Put
	case "PATCH":
		return item.Patch
	case "DELETE":
		return item.Delete
	case "HEAD":
		return item.Head
	case "OPTIONS":
		return item.Options
	case "TRACE":
		return item.Trace
	default:
		return nil
	}
}

func listOperations(doc *openapi3.T) []Operation {
	ops := make([]Operation, 0)
	for path, pathItem := range doc.Paths.Map() {
		appendOp := func(method string, op *openapi3.Operation) {
			if op == nil {
				return
			}
			contentTypes := make([]string, 0)
			hasJSON := false
			reason := ""
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				for ct := range op.RequestBody.Value.Content {
					contentTypes = append(contentTypes, ct)
					if isJSONMediaType(ct) {
						hasJSON = true
					}
				}
			}
			sort.Strings(contentTypes)
			if op.RequestBody == nil || op.RequestBody.Value == nil || len(contentTypes) == 0 {
				reason = "No request body"
			} else if !hasJSON {
				reason = nonJSONReason(contentTypes)
			}
			ops = append(ops, Operation{
				OperationID:       op.OperationID,
				Method:            strings.ToUpper(method),
				Path:              path,
				ContentTypes:      contentTypes,
				HasJSONBody:       hasJSON,
				JSONSupportReason: reason,
			})
		}

		appendOp("GET", pathItem.Get)
		appendOp("POST", pathItem.Post)
		appendOp("PUT", pathItem.Put)
		appendOp("PATCH", pathItem.Patch)
		appendOp("DELETE", pathItem.Delete)
		appendOp("HEAD", pathItem.Head)
		appendOp("OPTIONS", pathItem.Options)
		appendOp("TRACE", pathItem.Trace)
	}
	return ops
}

func nonJSONReason(contentTypes []string) string {
	if len(contentTypes) == 0 {
		return "No request body"
	}
	if len(contentTypes) == 1 {
		return fmt.Sprintf("Non-JSON body (%s)", contentTypes[0])
	}
	return fmt.Sprintf("Non-JSON body (%s)", strings.Join(contentTypes, ", "))
}

func normalize(raw []byte) (*openapi3.T, string, error) {
	var probe map[string]any
	if err := yaml.Unmarshal(raw, &probe); err != nil {
		return nil, "", &Error{Code: ErrCodeInvalidSpec, Message: fmt.Sprintf("invalid yaml/json: %v", err)}
	}

	if swagger, ok := probe["swagger"].(string); ok && swagger == "2.0" {
		doc2, err := parseSwagger2(raw)
		if err != nil {
			return nil, "", &Error{Code: ErrCodeInvalidSpec, Message: fmt.Sprintf("invalid swagger 2.0 doc: %v", err)}
		}
		doc3, err := openapi2conv.ToV3(doc2)
		if err != nil {
			return nil, "", &Error{Code: ErrCodeInvalidSpec, Message: fmt.Sprintf("failed swagger2 conversion: %v", err)}
		}
		return doc3, "swagger-2.0", nil
	}

	if _, ok := probe["openapi"]; ok {
		loader := openapi3.NewLoader()
		doc3, err := loader.LoadFromData(raw)
		if err != nil {
			return nil, "", &Error{Code: ErrCodeInvalidSpec, Message: fmt.Sprintf("invalid openapi 3 spec: %v", err)}
		}
		version := "openapi-3"
		if v, ok := probe["openapi"].(string); ok {
			version = v
		}
		return doc3, version, nil
	}

	return nil, "", &Error{Code: ErrCodeUnsupportedSpecFormat, Message: "spec must contain openapi or swagger: 2.0"}
}

func xmlOnly(content openapi3.Content) bool {
	if len(content) == 0 {
		return false
	}
	for ct := range content {
		if isJSONMediaType(ct) {
			return false
		}
		if !strings.Contains(strings.ToLower(ct), "xml") {
			return false
		}
	}
	return true
}

func normalizeMediaType(contentType string) string {
	ct := strings.TrimSpace(strings.ToLower(contentType))
	if idx := strings.Index(ct, ";"); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	return ct
}

func isJSONMediaType(contentType string) bool {
	base := normalizeMediaType(contentType)
	switch {
	case base == "application/json":
		return true
	case base == "text/json":
		return true
	case strings.HasSuffix(base, "+json"):
		return true
	default:
		return false
	}
}

func pickBestMediaType(content openapi3.Content, requested string) (*openapi3.MediaType, string, bool) {
	if len(content) == 0 {
		return nil, "", false
	}
	requestedBase := normalizeMediaType(requested)
	bestScore := math.MinInt32
	var (
		bestMedia *openapi3.MediaType
		bestType  string
	)

	for ct, media := range content {
		if !isJSONMediaType(ct) {
			continue
		}
		score := mediaTypeScore(ct, requested, requestedBase)
		if score > bestScore {
			bestScore = score
			bestMedia = media
			bestType = ct
		}
	}
	if bestMedia == nil {
		return nil, "", false
	}
	return bestMedia, bestType, true
}

func mediaTypeScore(candidate, requested, requestedBase string) int {
	candidateRaw := strings.TrimSpace(strings.ToLower(candidate))
	requestedRaw := strings.TrimSpace(strings.ToLower(requested))
	candidateBase := normalizeMediaType(candidate)

	switch {
	case candidateRaw == requestedRaw:
		return 1000
	case candidateBase == requestedBase:
		return 900
	case requestedBase == "application/json" && candidateBase == "application/json":
		return 800
	case strings.HasSuffix(candidateBase, "+json"):
		return 700
	case candidateBase == "text/json":
		return 600
	default:
		return 500
	}
}

func specID(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:8])
}

func parseSwagger2(raw []byte) (*openapi2.T, error) {
	// Swagger 2.0 JSON should decode through openapi2.T's custom JSON unmarshaler.
	var doc2 openapi2.T
	if err := json.Unmarshal(raw, &doc2); err == nil {
		return &doc2, nil
	}

	// For YAML inputs, decode to generic structure then re-encode as JSON.
	var generic any
	if err := yaml.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	jsonReady := normalizeYAML(generic)
	b, err := json.Marshal(jsonReady)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &doc2); err != nil {
		return nil, err
	}
	return &doc2, nil
}

func normalizeYAML(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeYAML(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalizeYAML(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeYAML(val)
		}
		return out
	default:
		return v
	}
}
