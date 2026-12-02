package apierror

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

// testCode is built as a literal, not with define, so it stays out of Codes.
var testCode = Code{id: "test_too_many", status: http.StatusConflict, message: "{{count}} games are already in {{pool}}"}

// serve answers a request with err through Echo's own error handler, the way
// a handler returning it is answered.
func serve(t *testing.T, err error) (int, map[string]any) {
	t.Helper()
	e := echo.New()
	e.GET("/", func(*echo.Context) error { return err })
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return rec.Code, body
}

func TestResponseBody(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		want   map[string]any
	}{
		{
			name:   "generic code, no params",
			err:    New(NotFound),
			status: http.StatusNotFound,
			want:   map[string]any{"message": "not found", "code": "not_found"},
		},
		{
			name:   "error-field shape",
			err:    New(Forbidden).InErrorField(),
			status: http.StatusForbidden,
			want:   map[string]any{"error": "admin access required", "code": "forbidden"},
		},
		{
			name:   "params fill the English message and travel with the code",
			err:    New(testCode, P("count", 3), P("pool", "Backlog")),
			status: http.StatusConflict,
			want: map[string]any{
				"message": "3 games are already in Backlog",
				"code":    "test_too_many",
				"params":  map[string]any{"count": float64(3), "pool": "Backlog"},
			},
		},
		{
			name:   "a placeholder without a param is left as it is",
			err:    New(testCode, P("count", 3)),
			status: http.StatusConflict,
			want: map[string]any{
				"message": "3 games are already in {{pool}}",
				"code":    "test_too_many",
				"params":  map[string]any{"count": float64(3)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := serve(t, tt.err)
			if status != tt.status {
				t.Errorf("status = %d, want %d", status, tt.status)
			}
			got, _ := json.Marshal(body)
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}
