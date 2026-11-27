package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/hexagonal-go/internal/adapters/driven/memory"
	"github.com/example/hexagonal-go/internal/adapters/driving/httpapi"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

type client struct {
	t *testing.T
	h http.Handler
}

func newClient(t *testing.T, ready func(context.Context) error) *client {
	t.Helper()
	n := 0
	svc := app.NewTaskService(memory.NewTaskRepository(), memory.Transactor{},
		func() task.ID { n++; return task.ID(fmt.Sprintf("id-%03d", n)) },
		func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) })
	if ready == nil {
		ready = func(context.Context) error { return nil }
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &client{t, httpapi.NewHandler(svc, logger, ready)}
}

type response struct {
	*httptest.ResponseRecorder
	body map[string]any
}

func (c *client) do(method, path, body string, header ...string) response {
	c.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	res := response{ResponseRecorder: rec}
	_ = json.Unmarshal(rec.Body.Bytes(), &res.body)
	return res
}

func (c *client) create(title string) response {
	c.t.Helper()
	res := c.do("POST", "/v1/tasks", fmt.Sprintf(`{"title":%q}`, title))
	if res.Code != http.StatusCreated {
		c.t.Fatalf("create: %d %s", res.Code, res.Body)
	}
	return res
}

func assertProblem(t *testing.T, res response, status int) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("status = %d, want %d; body %s", res.Code, status, res.Body)
	}
	if ct := res.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content-type = %q, want application/problem+json", ct)
	}
	if got, _ := res.body["status"].(float64); int(got) != status {
		t.Errorf("problem.status = %v, want %d", res.body["status"], status)
	}
	if res.body["title"] == "" || res.body["type"] == "" {
		t.Errorf("problem missing title/type: %s", res.Body)
	}
}

func TestCreateTask(t *testing.T) {
	c := newClient(t, nil)
	res := c.create("Write the README")

	if res.Header().Get("ETag") != `"1"` {
		t.Errorf("ETag = %q, want \"1\"", res.Header().Get("ETag"))
	}
	if res.Header().Get("Location") != "/v1/tasks/id-001" {
		t.Errorf("Location = %q", res.Header().Get("Location"))
	}
	if res.body["title"] != "Write the README" || res.body["status"] != "open" || res.body["version"] != 1.0 {
		t.Errorf("body = %s", res.Body)
	}
}

func TestCreateTaskBlankTitle(t *testing.T) {
	assertProblem(t, newClient(t, nil).do("POST", "/v1/tasks", `{"title":"  "}`), http.StatusUnprocessableEntity)
}

func TestCreateTaskMalformedBody(t *testing.T) {
	assertProblem(t, newClient(t, nil).do("POST", "/v1/tasks", `{"title":`), http.StatusBadRequest)
}

func TestGetTask(t *testing.T) {
	c := newClient(t, nil)
	c.create("A")
	res := c.do("GET", "/v1/tasks/id-001", "")
	if res.Code != http.StatusOK || res.Header().Get("ETag") != `"1"` || res.body["id"] != "id-001" {
		t.Fatalf("%d %v %s", res.Code, res.Header(), res.Body)
	}
}

func TestGetTaskNotFound(t *testing.T) {
	assertProblem(t, newClient(t, nil).do("GET", "/v1/tasks/nope", ""), http.StatusNotFound)
}

func TestActionLifecycle(t *testing.T) {
	c := newClient(t, nil)
	c.create("A")
	steps := []struct {
		path, body, wantStatus, wantTitle string
	}{
		{"complete", "", "completed", "A"},
		{"reopen", "", "open", "A"},
		{"rename", `{"title":"B"}`, "open", "B"},
		{"archive", "", "archived", "B"},
	}
	for i, s := range steps {
		etag := fmt.Sprintf(`"%d"`, i+1)
		res := c.do("POST", "/v1/tasks/id-001/"+s.path, s.body, "If-Match", etag)
		if res.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", s.path, res.Code, res.Body)
		}
		if res.body["status"] != s.wantStatus || res.body["title"] != s.wantTitle {
			t.Errorf("%s: body %s", s.path, res.Body)
		}
		if want := fmt.Sprintf(`"%d"`, i+2); res.Header().Get("ETag") != want {
			t.Errorf("%s: ETag = %q, want %q", s.path, res.Header().Get("ETag"), want)
		}
	}
}

func TestActionPreconditions(t *testing.T) {
	c := newClient(t, nil)
	c.create("A")

	assertProblem(t, c.do("POST", "/v1/tasks/id-001/complete", ""), http.StatusPreconditionRequired)
	assertProblem(t, c.do("POST", "/v1/tasks/id-001/complete", "", "If-Match", "1"), http.StatusBadRequest)
	assertProblem(t, c.do("POST", "/v1/tasks/id-001/complete", "", "If-Match", "*"), http.StatusBadRequest)
	assertProblem(t, c.do("POST", "/v1/tasks/id-001/complete", "", "If-Match", `"7"`), http.StatusPreconditionFailed)
	assertProblem(t, c.do("POST", "/v1/tasks/nope/complete", "", "If-Match", `"1"`), http.StatusNotFound)
}

func TestActionInvalidTransition(t *testing.T) {
	c := newClient(t, nil)
	c.create("A")
	assertProblem(t, c.do("POST", "/v1/tasks/id-001/reopen", "", "If-Match", `"1"`), http.StatusConflict)
}

func TestRenameBlankTitle(t *testing.T) {
	c := newClient(t, nil)
	c.create("A")
	assertProblem(t, c.do("POST", "/v1/tasks/id-001/rename", `{"title":""}`, "If-Match", `"1"`), http.StatusUnprocessableEntity)
}

func ids(res response) []string {
	var out []string
	items, _ := res.body["items"].([]any)
	for _, it := range items {
		out = append(out, it.(map[string]any)["id"].(string))
	}
	return out
}

func TestListTasks(t *testing.T) {
	c := newClient(t, nil)
	for _, title := range []string{"A", "B", "C"} {
		c.create(title)
	}
	c.do("POST", "/v1/tasks/id-002/archive", "", "If-Match", `"1"`)

	res := c.do("GET", "/v1/tasks", "")
	if got := fmt.Sprint(ids(res)); got != "[id-001 id-003]" || res.body["nextCursor"] != nil {
		t.Errorf("default list = %s, nextCursor %v", got, res.body["nextCursor"])
	}

	res = c.do("GET", "/v1/tasks?status=archived&status=open", "")
	if got := fmt.Sprint(ids(res)); got != "[id-001 id-002 id-003]" {
		t.Errorf("filtered list = %s", got)
	}

	res = c.do("GET", "/v1/tasks?status=open&status=archived&limit=2", "")
	if got := fmt.Sprint(ids(res)); got != "[id-001 id-002]" || res.body["nextCursor"] != "id-002" {
		t.Fatalf("page 1 = %s, cursor %v", got, res.body["nextCursor"])
	}
	res = c.do("GET", "/v1/tasks?status=open&status=archived&limit=2&after=id-002", "")
	if got := fmt.Sprint(ids(res)); got != "[id-003]" || res.body["nextCursor"] != nil {
		t.Errorf("page 2 = %s, cursor %v", got, res.body["nextCursor"])
	}
}

func TestListTasksEmptyIsArray(t *testing.T) {
	res := newClient(t, nil).do("GET", "/v1/tasks", "")
	if !strings.Contains(res.Body.String(), `"items":[]`) {
		t.Errorf("body = %s, want items: []", res.Body)
	}
}

func TestListTasksBadParams(t *testing.T) {
	c := newClient(t, nil)
	for _, q := range []string{"status=bogus", "limit=abc", "limit=0", "limit=101"} {
		t.Run(q, func(t *testing.T) {
			assertProblem(t, c.do("GET", "/v1/tasks?"+q, ""), http.StatusBadRequest)
		})
	}
}

func TestUnknownRouteIsProblem(t *testing.T) {
	assertProblem(t, newClient(t, nil).do("GET", "/v1/nope", ""), http.StatusNotFound)
}

func TestHealth(t *testing.T) {
	c := newClient(t, nil)
	if res := c.do("GET", "/healthz", ""); res.Code != http.StatusOK {
		t.Errorf("healthz = %d", res.Code)
	}
	if res := c.do("GET", "/readyz", ""); res.Code != http.StatusOK {
		t.Errorf("readyz = %d", res.Code)
	}
	down := newClient(t, func(context.Context) error { return errors.New("db down") })
	assertProblem(t, down.do("GET", "/readyz", ""), http.StatusServiceUnavailable)
}

func TestRequestID(t *testing.T) {
	c := newClient(t, nil)
	if res := c.do("GET", "/healthz", "", "X-Request-ID", "abc"); res.Header().Get("X-Request-ID") != "abc" {
		t.Errorf("echoed request id = %q", res.Header().Get("X-Request-ID"))
	}
	if res := c.do("GET", "/healthz", ""); res.Header().Get("X-Request-ID") == "" {
		t.Error("no request id generated")
	}
}
