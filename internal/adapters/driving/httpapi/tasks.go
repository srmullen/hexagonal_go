package httpapi

import (
	"context"
	"regexp"
	"strconv"

	"github.com/example/hexagonal-go/internal/adapters/driving/httpapi/gen"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

// server implements the generated StrictServerInterface by translating wire
// types to and from application service calls. It contains no business rules.
type server struct {
	svc *app.TaskService
}

var _ gen.StrictServerInterface = (*server)(nil)

func (s *server) ListTasks(ctx context.Context, req gen.ListTasksRequestObject) (gen.ListTasksResponseObject, error) {
	var p app.ListTasksParams
	if req.Params.Status != nil {
		for _, st := range *req.Params.Status {
			if !st.Valid() {
				return nil, badRequest("unknown status %q", st)
			}
			p.Statuses = append(p.Statuses, task.Status(st))
		}
	}
	if req.Params.After != nil {
		p.After = task.ID(*req.Params.After)
	}
	if req.Params.Limit != nil {
		if l := *req.Params.Limit; l < 1 || l > app.MaxListLimit {
			return nil, badRequest("limit must be between 1 and %d", app.MaxListLimit)
		}
		p.Limit = *req.Params.Limit
	}

	page, err := s.svc.ListTasks(ctx, p)
	if err != nil {
		return nil, err
	}
	out := gen.ListTasks200JSONResponse{Items: make([]gen.Task, len(page.Tasks))}
	for i, t := range page.Tasks {
		out.Items[i] = toWire(t)
	}
	if page.NextCursor != "" {
		c := string(page.NextCursor)
		out.NextCursor = &c
	}
	return out, nil
}

func (s *server) CreateTask(ctx context.Context, req gen.CreateTaskRequestObject) (gen.CreateTaskResponseObject, error) {
	t, err := s.svc.CreateTask(ctx, req.Body.Title)
	if err != nil {
		return nil, err
	}
	etag, location := etagOf(t), "/v1/tasks/"+string(t.ID())
	return gen.CreateTask201JSONResponse{
		Body:    toWire(t),
		Headers: gen.CreateTask201ResponseHeaders{ETag: &etag, Location: &location},
	}, nil
}

func (s *server) GetTask(ctx context.Context, req gen.GetTaskRequestObject) (gen.GetTaskResponseObject, error) {
	t, err := s.svc.GetTask(ctx, task.ID(req.TaskId))
	if err != nil {
		return nil, err
	}
	return gen.GetTask200JSONResponse{TaskJSONResponse: taskResponse(t)}, nil
}

func (s *server) CompleteTask(ctx context.Context, req gen.CompleteTaskRequestObject) (gen.CompleteTaskResponseObject, error) {
	v, err := parseIfMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	t, err := s.svc.CompleteTask(ctx, task.ID(req.TaskId), v)
	if err != nil {
		return nil, err
	}
	return gen.CompleteTask200JSONResponse{TaskJSONResponse: taskResponse(t)}, nil
}

func (s *server) ReopenTask(ctx context.Context, req gen.ReopenTaskRequestObject) (gen.ReopenTaskResponseObject, error) {
	v, err := parseIfMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	t, err := s.svc.ReopenTask(ctx, task.ID(req.TaskId), v)
	if err != nil {
		return nil, err
	}
	return gen.ReopenTask200JSONResponse{TaskJSONResponse: taskResponse(t)}, nil
}

func (s *server) ArchiveTask(ctx context.Context, req gen.ArchiveTaskRequestObject) (gen.ArchiveTaskResponseObject, error) {
	v, err := parseIfMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	t, err := s.svc.ArchiveTask(ctx, task.ID(req.TaskId), v)
	if err != nil {
		return nil, err
	}
	return gen.ArchiveTask200JSONResponse{TaskJSONResponse: taskResponse(t)}, nil
}

func (s *server) RenameTask(ctx context.Context, req gen.RenameTaskRequestObject) (gen.RenameTaskResponseObject, error) {
	v, err := parseIfMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	t, err := s.svc.RenameTask(ctx, task.ID(req.TaskId), req.Body.Title, v)
	if err != nil {
		return nil, err
	}
	return gen.RenameTask200JSONResponse{TaskJSONResponse: taskResponse(t)}, nil
}

func toWire(t *task.Task) gen.Task {
	return gen.Task{
		Id:        string(t.ID()),
		Title:     t.Title(),
		Status:    gen.Status(t.Status()),
		Version:   t.Version(),
		CreatedAt: t.CreatedAt(),
		UpdatedAt: t.UpdatedAt(),
	}
}

func taskResponse(t *task.Task) gen.TaskJSONResponse {
	etag := etagOf(t)
	return gen.TaskJSONResponse{Body: toWire(t), Headers: gen.TaskResponseHeaders{ETag: &etag}}
}

// etagOf renders a Task's Version as a strong entity tag.
func etagOf(t *task.Task) string {
	return `"` + strconv.Itoa(t.Version()) + `"`
}

var strongETag = regexp.MustCompile(`^"(\d{1,18})"$`)

// parseIfMatch extracts the expected Version. Only a single strong ETag is
// accepted: weak tags never match under If-Match, and "*" would bypass the
// concurrency check the header exists to enforce.
func parseIfMatch(h *string) (int, error) {
	if h == nil || *h == "" {
		return 0, errMissingIfMatch
	}
	m := strongETag.FindStringSubmatch(*h)
	if m == nil {
		return 0, badRequest(`If-Match must be a single strong ETag such as "3"`)
	}
	v, _ := strconv.Atoi(m[1])
	return v, nil
}
