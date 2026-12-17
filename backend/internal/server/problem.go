package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type reqIDCtxKey struct{}

// ContextWithRequestID stores the request ID in the context.
func ContextWithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, reqIDCtxKey{}, id)
}

// RequestIDFromContext retrieves the request ID from context, if present.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(reqIDCtxKey{}).(string); ok {
		return v
	}
	return ""
}

// FieldError describes a single validation error on a request field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ProblemDetail implements RFC 9457 Problem Details for HTTP APIs.
type ProblemDetail struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail"`
	Code      string       `json:"code"`
	RequestID string       `json:"request_id,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
}

func problemTypeForCode(code string) string {
	slug := strings.ToLower(strings.ReplaceAll(code, "_", "-"))
	return "https://panopticore.io/problems/" + slug
}

func writeProblem(
	ctx context.Context,
	logger *slog.Logger,
	w http.ResponseWriter,
	status int,
	code string,
	title string,
	detail string,
	fieldErrors ...FieldError,
) {
	reqID := RequestIDFromContext(ctx)
	if reqID == "" {
		reqID = w.Header().Get("X-Request-Id")
	}

	payload := ProblemDetail{
		Type:      problemTypeForCode(code),
		Title:     title,
		Status:    status,
		Detail:    detail,
		Code:      code,
		RequestID: reqID,
		Errors:    fieldErrors,
	}

	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil && logger != nil {
		logger.ErrorContext(ctx, "encoding problem detail response", slog.String("error", err.Error()))
	}
}

func writeError(ctx context.Context, logger *slog.Logger, w http.ResponseWriter, status int, message string) {
	code := "INTERNAL_ERROR"
	title := http.StatusText(status)
	switch status {
	case http.StatusBadRequest:
		code = "VALIDATION_ERROR"
		title = "Validation Failed"
	case http.StatusUnauthorized:
		code = "UNAUTHORIZED"
		title = "Unauthorized"
	case http.StatusForbidden:
		code = "FORBIDDEN"
		title = "Forbidden"
	case http.StatusNotFound:
		code = "NOT_FOUND"
		title = "Not Found"
	case http.StatusConflict:
		code = "VERSION_CONFLICT"
		title = "Conflict"
	case http.StatusPreconditionFailed:
		code = "PRECONDITION_FAILED"
		title = "Precondition Failed"
	case http.StatusTooManyRequests:
		code = "RATE_LIMIT_EXCEEDED"
		title = "Rate Limit Exceeded"
	}
	writeProblem(ctx, logger, w, status, code, title, message)
}

// PageResponse is the uniform paginated collection envelope for all /api/v1 list endpoints.
type PageResponse[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

const (
	defaultPageLimit = 50
	maxPageLimit     = 200
)

func parsePagination(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	limit, _ = strconv.Atoi(q.Get("limit"))
	offset, _ = strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func paginateSlice[T any](items []T, limit, offset int) PageResponse[T] {
	total := len(items)
	if offset >= total {
		return PageResponse[T]{
			Items:  []T{},
			Total:  total,
			Limit:  limit,
			Offset: offset,
		}
	}
	end := offset + limit
	if end > total {
		end = total
	}
	sliced := items[offset:end]
	if sliced == nil {
		sliced = []T{}
	}
	return PageResponse[T]{
		Items:  sliced,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}
}
