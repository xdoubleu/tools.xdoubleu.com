package repositories

import "tools.xdoubleu.com/apps/todos/internal/services"

var (
	_ services.TaskStore    = (*Repository)(nil)
	_ services.SubtaskStore = (*Repository)(nil)
	_ services.ProjectStore = (*Repository)(nil)
	_ services.LabelStore   = (*Repository)(nil)
)
