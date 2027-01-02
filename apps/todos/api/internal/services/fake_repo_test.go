//nolint:exhaustruct // in-memory test doubles use zero values
package services_test

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

// fakeRepo is an in-memory Repository for service unit tests; no Postgres.
type fakeRepo struct {
	seq      int
	projects map[string]fakeProject
	labels   map[string]fakeLabel
	sections map[string]fakeSection
	tasks    map[string]fakeTask
	subtasks map[string]fakeSubtask
	comments map[string][]domain.Comment
	webhooks map[string]fakeWebhook
	calls    []string
}

type fakeProject struct {
	project domain.Project
	owner   string
}

type fakeLabel struct {
	label domain.Label
	owner string
}

type fakeSection struct {
	section domain.Section
	owner   string
}

type fakeTask struct {
	task       domain.Task
	owner      string
	webhookID  uuid.NullUUID
	externalID string
}

type fakeSubtask struct {
	subtask domain.Subtask
	taskID  string
	owner   string
}

type fakeWebhook struct {
	webhook domain.Webhook
	owner   string
}

var _ services.Repository = (*fakeRepo)(nil)

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		seq:      0,
		projects: map[string]fakeProject{},
		labels:   map[string]fakeLabel{},
		sections: map[string]fakeSection{},
		tasks:    map[string]fakeTask{},
		subtasks: map[string]fakeSubtask{},
		comments: map[string][]domain.Comment{},
		webhooks: map[string]fakeWebhook{},
		calls:    nil,
	}
}

func (r *fakeRepo) record(op string) { r.calls = append(r.calls, op) }

func (r *fakeRepo) newID() string {
	r.seq++
	return uuid.MustParse(
		fmt.Sprintf("00000000-0000-4000-8000-%012x", r.seq),
	).String()
}

func idOrNew(r *fakeRepo, id uuid.NullUUID) string {
	if id.Valid {
		return id.UUID.String()
	}
	return r.newID()
}

func cloneTask(t domain.Task) domain.Task {
	if t.LabelIDs != nil {
		t.LabelIDs = append([]string(nil), t.LabelIDs...)
	}
	if t.Subtasks != nil {
		t.Subtasks = append([]domain.Subtask(nil), t.Subtasks...)
	}
	return t
}

func (r *fakeRepo) attachTask(t fakeTask) domain.Task {
	out := cloneTask(t.task)
	out.Subtasks = nil
	for _, s := range r.subtasks {
		if s.taskID == t.task.ID {
			out.Subtasks = append(out.Subtasks, s.subtask)
		}
	}
	sort.Slice(out.Subtasks, func(i, j int) bool {
		return out.Subtasks[i].ID < out.Subtasks[j].ID
	})
	return out
}

func (r *fakeRepo) ownedTask(caller domain.Caller, id uuid.UUID) (fakeTask, bool) {
	t, ok := r.tasks[id.String()]
	if !ok || t.owner != caller.UserID {
		return fakeTask{}, false
	}
	return t, true
}

func (r *fakeRepo) ownedProject(
	caller domain.Caller,
	id uuid.UUID,
) (fakeProject, bool) {
	p, ok := r.projects[id.String()]
	if !ok || p.owner != caller.UserID {
		return fakeProject{}, false
	}
	return p, true
}

func (r *fakeRepo) checkTaskRefs(caller domain.Caller, in domain.TaskInput) error {
	if in.ProjectID.Valid {
		if _, ok := r.ownedProject(caller, in.ProjectID.UUID); !ok {
			return database.ErrResourceNotFound
		}
	}
	if in.SectionID.Valid {
		s, ok := r.sections[in.SectionID.UUID.String()]
		if !ok || s.owner != caller.UserID {
			return database.ErrResourceNotFound
		}
	}
	for _, id := range in.LabelIDs {
		l, ok := r.labels[id.String()]
		if !ok || l.owner != caller.UserID {
			return database.ErrResourceNotFound
		}
	}
	return nil
}

func labelsFromIDs(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

//nolint:gocognit // simple in-memory filter
func (r *fakeRepo) ListTasks(
	_ context.Context, caller domain.Caller, f domain.TaskFilter,
) ([]domain.Task, error) {
	r.record("ListTasks")
	var out []domain.Task
	for _, t := range r.tasks {
		if t.owner != caller.UserID {
			continue
		}
		if f.View == domain.ViewDone && !t.task.Done {
			continue
		}
		if f.View != domain.ViewDone && t.task.Done {
			continue
		}
		if f.ProjectID.Valid && t.task.ProjectID != f.ProjectID.UUID.String() {
			continue
		}
		if f.LabelID.Valid {
			found := false
			for _, id := range t.task.LabelIDs {
				if id == f.LabelID.UUID.String() {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, r.attachTask(t))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) GetTask(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) (domain.Task, error) {
	r.record("GetTask")
	t, ok := r.ownedTask(caller, id)
	if !ok {
		return domain.Task{}, database.ErrResourceNotFound
	}
	return r.attachTask(t), nil
}

func (r *fakeRepo) CreateTask(
	_ context.Context, caller domain.Caller, id uuid.NullUUID, in domain.TaskInput,
) (domain.Task, error) {
	r.record("CreateTask")
	if err := r.checkTaskRefs(caller, in); err != nil {
		return domain.Task{}, err
	}
	if id.Valid {
		if existing, ok := r.tasks[id.UUID.String()]; ok {
			if existing.owner != caller.UserID {
				return domain.Task{}, database.ErrResourceNotFound
			}
			return r.attachTask(existing), nil
		}
	}
	taskID := idOrNew(r, id)
	projectID := ""
	if in.ProjectID.Valid {
		projectID = in.ProjectID.UUID.String()
	}
	sectionID := ""
	if in.SectionID.Valid {
		sectionID = in.SectionID.UUID.String()
	}
	task := domain.Task{
		ID: taskID, Number: int64(len(r.tasks) + 1), Title: in.Title,
		Description: in.Description, ProjectID: projectID, SectionID: sectionID,
		DueDate: in.DueDate, Deadline: in.Deadline, RecurRule: in.RecurRule,
		Priority: in.Priority, Done: false, LabelIDs: labelsFromIDs(in.LabelIDs),
		Subtasks: nil,
	}
	r.tasks[taskID] = fakeTask{
		task: task, owner: caller.UserID, webhookID: in.WebhookID,
		externalID: in.ExternalID,
	}
	return r.attachTask(r.tasks[taskID]), nil
}

func (r *fakeRepo) UpdateTask(
	_ context.Context, caller domain.Caller, id uuid.UUID, in domain.TaskInput,
) (domain.Task, error) {
	r.record("UpdateTask")
	t, ok := r.ownedTask(caller, id)
	if !ok {
		return domain.Task{}, database.ErrResourceNotFound
	}
	if err := r.checkTaskRefs(caller, in); err != nil {
		return domain.Task{}, err
	}
	t.task.Title = in.Title
	t.task.Description = in.Description
	if in.ProjectID.Valid {
		t.task.ProjectID = in.ProjectID.UUID.String()
	} else {
		t.task.ProjectID = ""
	}
	if in.SectionID.Valid {
		t.task.SectionID = in.SectionID.UUID.String()
	} else {
		t.task.SectionID = ""
	}
	t.task.DueDate = in.DueDate
	t.task.Deadline = in.Deadline
	t.task.RecurRule = in.RecurRule
	t.task.Priority = in.Priority
	t.task.LabelIDs = labelsFromIDs(in.LabelIDs)
	r.tasks[id.String()] = t
	return r.attachTask(t), nil
}

func (r *fakeRepo) SetTaskDone(
	_ context.Context, caller domain.Caller, id uuid.UUID, done bool, _ time.Time,
) (domain.Task, error) {
	r.record("SetTaskDone")
	t, ok := r.ownedTask(caller, id)
	if !ok {
		return domain.Task{}, database.ErrResourceNotFound
	}
	t.task.Done = done
	r.tasks[id.String()] = t
	return r.attachTask(t), nil
}

func (r *fakeRepo) DeleteTask(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) error {
	r.record("DeleteTask")
	if _, ok := r.ownedTask(caller, id); !ok {
		return database.ErrResourceNotFound
	}
	delete(r.tasks, id.String())
	return nil
}

func (r *fakeRepo) CreateSubtask(
	_ context.Context, caller domain.Caller, taskID uuid.UUID,
	id uuid.NullUUID, title string,
) (domain.Subtask, error) {
	r.record("CreateSubtask")
	if _, ok := r.ownedTask(caller, taskID); !ok {
		return domain.Subtask{}, database.ErrResourceNotFound
	}
	subID := idOrNew(r, id)
	sub := domain.Subtask{ID: subID, Title: title, Done: false}
	r.subtasks[subID] = fakeSubtask{
		subtask: sub,
		taskID:  taskID.String(),
		owner:   caller.UserID,
	}
	return sub, nil
}

func (r *fakeRepo) UpdateSubtask(
	_ context.Context, caller domain.Caller, id uuid.UUID, title string, done bool,
) (domain.Subtask, error) {
	r.record("UpdateSubtask")
	sub, ok := r.subtasks[id.String()]
	if !ok || sub.owner != caller.UserID {
		return domain.Subtask{}, database.ErrResourceNotFound
	}
	sub.subtask.Title = title
	sub.subtask.Done = done
	r.subtasks[id.String()] = sub
	return sub.subtask, nil
}

func (r *fakeRepo) DeleteSubtask(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) error {
	r.record("DeleteSubtask")
	sub, ok := r.subtasks[id.String()]
	if !ok || sub.owner != caller.UserID {
		return database.ErrResourceNotFound
	}
	delete(r.subtasks, id.String())
	return nil
}

func (r *fakeRepo) ListProjects(
	_ context.Context, caller domain.Caller,
) ([]domain.Project, error) {
	r.record("ListProjects")
	out := []domain.Project{}
	for _, p := range r.projects {
		if p.owner == caller.UserID {
			out = append(out, p.project)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) GetProject(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) (domain.Project, error) {
	r.record("GetProject")
	p, ok := r.ownedProject(caller, id)
	if !ok {
		return domain.Project{}, database.ErrResourceNotFound
	}
	return p.project, nil
}

func (r *fakeRepo) CreateProject(
	_ context.Context, caller domain.Caller, id uuid.NullUUID,
	name, color string, locked bool,
) (domain.Project, error) {
	r.record("CreateProject")
	projectID := idOrNew(r, id)
	if existing, ok := r.projects[projectID]; ok && existing.owner == caller.UserID {
		return existing.project, nil
	}
	p := domain.Project{ID: projectID, Name: name, Color: color, Locked: locked}
	r.projects[projectID] = fakeProject{project: p, owner: caller.UserID}
	return p, nil
}

func (r *fakeRepo) UpdateProject(
	_ context.Context, caller domain.Caller, id uuid.UUID, name, color string,
) (domain.Project, error) {
	r.record("UpdateProject")
	p, ok := r.ownedProject(caller, id)
	if !ok {
		return domain.Project{}, database.ErrResourceNotFound
	}
	p.project.Name = name
	p.project.Color = color
	r.projects[id.String()] = p
	return p.project, nil
}

func (r *fakeRepo) DeleteProject(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) error {
	r.record("DeleteProject")
	if _, ok := r.ownedProject(caller, id); !ok {
		return database.ErrResourceNotFound
	}
	delete(r.projects, id.String())
	for key, t := range r.tasks {
		if t.owner == caller.UserID && t.task.ProjectID == id.String() {
			t.task.ProjectID = ""
			t.task.SectionID = ""
			r.tasks[key] = t
		}
	}
	return nil
}

func (r *fakeRepo) ListLabels(
	_ context.Context, caller domain.Caller,
) ([]domain.Label, error) {
	r.record("ListLabels")
	out := []domain.Label{}
	for _, l := range r.labels {
		if l.owner == caller.UserID {
			out = append(out, l.label)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) CreateLabel(
	_ context.Context, userID string, id uuid.NullUUID, name, color string,
) (domain.Label, error) {
	r.record("CreateLabel")
	labelID := idOrNew(r, id)
	if existing, ok := r.labels[labelID]; ok && existing.owner == userID {
		return existing.label, nil
	}
	l := domain.Label{ID: labelID, Name: name, Color: color, Locked: false}
	r.labels[labelID] = fakeLabel{label: l, owner: userID}
	return l, nil
}

func (r *fakeRepo) UpdateLabel(
	_ context.Context, userID string, id uuid.UUID, name, color string,
) (domain.Label, error) {
	r.record("UpdateLabel")
	l, ok := r.labels[id.String()]
	if !ok || l.owner != userID {
		return domain.Label{}, database.ErrResourceNotFound
	}
	l.label.Name = name
	l.label.Color = color
	r.labels[id.String()] = l
	return l.label, nil
}

func (r *fakeRepo) DeleteLabel(
	_ context.Context, userID string, id uuid.UUID,
) error {
	r.record("DeleteLabel")
	l, ok := r.labels[id.String()]
	if !ok || l.owner != userID {
		return database.ErrResourceNotFound
	}
	delete(r.labels, id.String())
	return nil
}

func (r *fakeRepo) ListSections(
	_ context.Context, caller domain.Caller, projectID uuid.NullUUID,
) ([]domain.Section, error) {
	r.record("ListSections")
	out := []domain.Section{}
	for _, s := range r.sections {
		if s.owner != caller.UserID {
			continue
		}
		if projectID.Valid && s.section.ProjectID != projectID.UUID.String() {
			continue
		}
		out = append(out, s.section)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) GetSection(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) (domain.Section, error) {
	r.record("GetSection")
	s, ok := r.sections[id.String()]
	if !ok || s.owner != caller.UserID {
		return domain.Section{}, database.ErrResourceNotFound
	}
	return s.section, nil
}

func (r *fakeRepo) CreateSection(
	_ context.Context, caller domain.Caller, id uuid.NullUUID, projectID uuid.UUID,
	name string, position int,
) (domain.Section, error) {
	r.record("CreateSection")
	if _, ok := r.ownedProject(caller, projectID); !ok {
		return domain.Section{}, database.ErrResourceNotFound
	}
	sectionID := idOrNew(r, id)
	if existing, ok := r.sections[sectionID]; ok && existing.owner == caller.UserID {
		return existing.section, nil
	}
	s := domain.Section{
		ID: sectionID, ProjectID: projectID.String(), Name: name, Position: position,
	}
	r.sections[sectionID] = fakeSection{section: s, owner: caller.UserID}
	return s, nil
}

func (r *fakeRepo) UpdateSection(
	_ context.Context, caller domain.Caller, id uuid.UUID, name string, position int,
) (domain.Section, error) {
	r.record("UpdateSection")
	s, ok := r.sections[id.String()]
	if !ok || s.owner != caller.UserID {
		return domain.Section{}, database.ErrResourceNotFound
	}
	s.section.Name = name
	s.section.Position = position
	r.sections[id.String()] = s
	return s.section, nil
}

func (r *fakeRepo) DeleteSection(
	_ context.Context, caller domain.Caller, id uuid.UUID,
) error {
	r.record("DeleteSection")
	s, ok := r.sections[id.String()]
	if !ok || s.owner != caller.UserID {
		return database.ErrResourceNotFound
	}
	delete(r.sections, id.String())
	for key, t := range r.tasks {
		if t.owner == caller.UserID && t.task.SectionID == id.String() {
			t.task.SectionID = ""
			r.tasks[key] = t
		}
	}
	return nil
}

func (r *fakeRepo) ListComments(
	_ context.Context, caller domain.Caller, taskID uuid.UUID,
) ([]domain.Comment, error) {
	r.record("ListComments")
	if _, ok := r.ownedTask(caller, taskID); !ok {
		return nil, database.ErrResourceNotFound
	}
	out := append([]domain.Comment(nil), r.comments[taskID.String()]...)
	return out, nil
}

func (r *fakeRepo) AddComment(
	_ context.Context, caller domain.Caller, taskID uuid.UUID, author, body string,
) (domain.Comment, error) {
	r.record("AddComment")
	if _, ok := r.ownedTask(caller, taskID); !ok {
		return domain.Comment{}, database.ErrResourceNotFound
	}
	c := domain.Comment{
		ID: r.newID(), TaskID: taskID.String(), Author: author, Body: body,
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	r.comments[taskID.String()] = append(r.comments[taskID.String()], c)
	return c, nil
}

func (r *fakeRepo) ListWebhooks(
	_ context.Context, userID string, projectID uuid.NullUUID,
) ([]domain.Webhook, error) {
	r.record("ListWebhooks")
	out := []domain.Webhook{}
	for _, w := range r.webhooks {
		if w.owner != userID {
			continue
		}
		if projectID.Valid && w.webhook.ProjectID != projectID.UUID.String() {
			continue
		}
		out = append(out, w.webhook)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) CreateWebhook(
	_ context.Context, userID string, projectID uuid.UUID, name string,
) (domain.Webhook, error) {
	r.record("CreateWebhook")
	caller := domain.Caller{UserID: userID, Groups: []string{}, Admin: false}
	if _, ok := r.ownedProject(caller, projectID); !ok {
		return domain.Webhook{}, database.ErrResourceNotFound
	}
	w := domain.Webhook{
		ID: r.newID(), OwnerUserID: userID, ProjectID: projectID.String(), Name: name,
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	r.webhooks[w.ID] = fakeWebhook{webhook: w, owner: userID}
	return w, nil
}

func (r *fakeRepo) UpdateWebhook(
	_ context.Context, userID string, id uuid.UUID, name string,
) (domain.Webhook, error) {
	r.record("UpdateWebhook")
	w, ok := r.webhooks[id.String()]
	if !ok || w.owner != userID {
		return domain.Webhook{}, database.ErrResourceNotFound
	}
	w.webhook.Name = name
	r.webhooks[id.String()] = w
	return w.webhook, nil
}

func (r *fakeRepo) DeleteWebhook(
	_ context.Context, userID string, id uuid.UUID,
) error {
	r.record("DeleteWebhook")
	w, ok := r.webhooks[id.String()]
	if !ok || w.owner != userID {
		return database.ErrResourceNotFound
	}
	delete(r.webhooks, id.String())
	return nil
}

func (r *fakeRepo) GetWebhook(
	_ context.Context, userID string, id uuid.UUID,
) (domain.Webhook, error) {
	r.record("GetWebhook")
	w, ok := r.webhooks[id.String()]
	if !ok || w.owner != userID {
		return domain.Webhook{}, database.ErrResourceNotFound
	}
	return w.webhook, nil
}

func (r *fakeRepo) FindWebhookTask(
	_ context.Context, userID string, webhookID uuid.UUID, externalID string,
) (domain.Task, error) {
	r.record("FindWebhookTask")
	for _, t := range r.tasks {
		if t.owner == userID && t.webhookID.Valid &&
			t.webhookID.UUID == webhookID && t.externalID == externalID {
			return r.attachTask(t), nil
		}
	}
	return domain.Task{}, database.ErrResourceNotFound
}
