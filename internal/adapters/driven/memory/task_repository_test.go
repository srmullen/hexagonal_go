package memory_test

import (
	"testing"

	"github.com/example/hexagonal-go/internal/adapters/driven/memory"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/app/apptest"
)

func TestTaskRepository(t *testing.T) {
	apptest.TaskRepositoryContract(t, func(*testing.T) app.TaskRepository {
		return memory.NewTaskRepository()
	})
}
