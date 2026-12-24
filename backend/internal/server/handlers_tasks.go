package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/survey"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

// actorOf returns the signed-in user with the highest role.
func actorOf(ctx context.Context) tasks.Actor {
	p, _ := auth.PrincipalFromContext(ctx)
	a := tasks.Actor{ID: p.UserID, Email: p.Email, Role: domain.RoleViewer}
	for _, role := range []domain.Role{domain.RoleAdmin, domain.RoleArchitect, domain.RoleContributor} {
		if slices.Contains(p.Roles, role) {
			a.Role = role
			break
		}
	}
	return a
}

// withTaskUpdate updates tasks after changes of Fact Sheets. A change of a single one is visible at once.
func withTaskUpdate(logger *slog.Logger, repo store.Repository, work *tasks.Service, surveys *survey.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if !changesTechnology(r) {
			return
		}
		rest, single := strings.CutPrefix(r.URL.Path, "/api/v1/components/")
		id, _, _ := strings.Cut(rest, "/")
		if !single || slices.Contains([]string{"bulk", "query", "tree"}, id) {
			if id != "query" && id != "tree" {
				work.Trigger()
			}
			return
		}
		ctx, now := context.WithoutCancel(r.Context()), time.Now().UTC()
		for _, sync := range []func() error{
			func() error { return tasks.Sync(ctx, repo, now, domain.ComponentID(id)) },
			func() error { return surveys.Sync(ctx, now, domain.ComponentID(id)) },
		} {
			if err := sync(); err != nil {
				logger.WarnContext(ctx, "updating tasks failed", slog.String("error", err.Error()))
			}
		}
	})
}

func (h *apiHandler) registerTasks(mux *http.ServeMux, route routeFunc) {
	route(mux, "GET /api/v1/tasks", domain.RoleViewer, h.handleListTasks)
	route(mux, "POST /api/v1/tasks", domain.RoleContributor, h.handleCreateTask)
	route(mux, "PATCH /api/v1/tasks/{id}", domain.RoleViewer, h.handleUpdateTask)
	route(mux, "GET /api/v1/me/notifications", domain.RoleViewer, h.handleGetNotifications)
	route(mux, "PUT /api/v1/me/notifications", domain.RoleViewer, h.handleSaveNotifications)
	route(mux, "GET /api/v1/admin/emails", domain.RoleAdmin, h.handleListEmails)
	route(mux, "POST /api/v1/admin/emails/retry", domain.RoleAdmin, h.handleRetryEmails)

	route(mux, "GET /api/v1/surveys", domain.RoleContributor, h.handleListSurveys)
	route(mux, "POST /api/v1/surveys", domain.RoleContributor, h.handleCreateSurvey)
	route(mux, "GET /api/v1/surveys/{id}", domain.RoleContributor, h.handleGetSurvey)
	route(mux, "PATCH /api/v1/surveys/{id}", domain.RoleContributor, h.handleUpdateSurvey)
	route(mux, "DELETE /api/v1/surveys/{id}", domain.RoleAdmin, h.handleDeleteSurvey)
	route(mux, "POST /api/v1/surveys/{id}/preview", domain.RoleContributor, h.handlePreviewSurvey)
	route(mux, "POST /api/v1/surveys/{id}/start", domain.RoleContributor, h.handleStartSurvey)
	route(mux, "POST /api/v1/surveys/{id}/remind", domain.RoleContributor, h.handleRemindSurvey)
	route(mux, "POST /api/v1/surveys/{id}/close", domain.RoleContributor, h.handleCloseSurvey)
	route(mux, "GET /api/v1/surveys/{id}/results", domain.RoleContributor, h.handleSurveyResults)
	route(mux, "GET /api/v1/surveys/{id}/results.csv", domain.RoleContributor, h.handleSurveyCSV)
	route(mux, "POST /api/v1/surveys/{id}/proposals", domain.RoleContributor, h.handleDecideProposals)
	route(mux, "GET /api/v1/survey-items", domain.RoleViewer, h.handleSurveyForm)
	route(mux, "PUT /api/v1/survey-items/{id}/draft", domain.RoleViewer, h.handleSaveSurveyDraft)
	route(mux, "POST /api/v1/survey-items/{id}/submit", domain.RoleViewer, h.handleSubmitSurveyItem)
	route(mux, "POST /api/v1/survey-items/{id}/forward", domain.RoleViewer, h.handleForwardSurveyItem)
}

func (h *apiHandler) handleListTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := tasks.List(r.Context(), h.repo, actorOf(r.Context()), tasks.Filter{
		Scope: q.Get("scope"), Status: q.Get("status"), ComponentID: domain.ComponentID(q.Get("component")),
	}, time.Now())
	respondPage(h, w, r, items, err)
}

func (h *apiHandler) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var in tasks.Input
	if !h.decodeBody(w, r, &in) {
		return
	}
	created, err := tasks.Create(r.Context(), h.repo, actorOf(r.Context()), in, time.Now().UTC())
	h.respond(w, r, http.StatusCreated, created, err)
}

func (h *apiHandler) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	var in tasks.Input
	if !h.decodeBody(w, r, &in) {
		return
	}
	in.Version = parseExpectedVersion(r.Header.Get("If-Match"), in.Version)
	updated, err := tasks.Update(r.Context(), h.repo, actorOf(r.Context()), r.PathValue("id"), in, time.Now().UTC())
	h.respond(w, r, http.StatusOK, updated, err)
}

type notificationView struct {
	DigestEnabled bool   `json:"digest_enabled"`
	Locale        string `json:"locale"`
	MailEnabled   bool   `json:"mail_enabled"`
}

func (h *apiHandler) handleGetNotifications(w http.ResponseWriter, r *http.Request) {
	s, err := tasks.Settings(r.Context(), h.repo, actorOf(r.Context()).ID)
	h.respond(w, r, http.StatusOK, notificationView{s.DigestEnabled, s.Locale, h.tasks.MailEnabled()}, err)
}

func (h *apiHandler) handleSaveNotifications(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DigestEnabled *bool  `json:"digest_enabled"`
		Locale        string `json:"locale"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	s, err := tasks.Settings(r.Context(), h.repo, actorOf(r.Context()).ID)
	if err == nil {
		if req.DigestEnabled != nil {
			s.DigestEnabled = *req.DigestEnabled
		}
		if req.Locale == "de-DE" || req.Locale == "en-US" {
			s.Locale = req.Locale
		}
		err = store.PutRows(r.Context(), h.repo, s)
	}
	h.respond(w, r, http.StatusOK, notificationView{s.DigestEnabled, s.Locale, h.tasks.MailEnabled()}, err)
}

func (h *apiHandler) handleListEmails(w http.ResponseWriter, r *http.Request) {
	items, err := h.tasks.Undelivered(r.Context())
	h.respond(w, r, http.StatusOK, map[string]any{"mail_enabled": h.tasks.MailEnabled(), "items": items, "total": len(items)}, err)
}

func (h *apiHandler) handleRetryEmails(w http.ResponseWriter, r *http.Request) {
	if err := h.tasks.Retry(r.Context()); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.handleListEmails(w, r)
}

func (h *apiHandler) handleListSurveys(w http.ResponseWriter, r *http.Request) {
	items, err := h.surveys.List(r.Context(), actorOf(r.Context()))
	respondPage(h, w, r, items, err)
}

func (h *apiHandler) handleCreateSurvey(w http.ResponseWriter, r *http.Request) {
	var in survey.Input
	if !h.decodeBody(w, r, &in) {
		return
	}
	created, err := h.surveys.Create(r.Context(), actorOf(r.Context()), in)
	h.respond(w, r, http.StatusCreated, created, err)
}

func (h *apiHandler) handleGetSurvey(w http.ResponseWriter, r *http.Request) {
	s, err := h.surveys.Get(r.Context(), actorOf(r.Context()), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *apiHandler) handleUpdateSurvey(w http.ResponseWriter, r *http.Request) {
	var in survey.Input
	if !h.decodeBody(w, r, &in) {
		return
	}
	in.Version = parseExpectedVersion(r.Header.Get("If-Match"), in.Version)
	s, err := h.surveys.Update(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *apiHandler) handleDeleteSurvey(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, http.StatusNoContent, nil, h.surveys.Delete(r.Context(), actorOf(r.Context()), r.PathValue("id")))
}

func (h *apiHandler) handlePreviewSurvey(w http.ResponseWriter, r *http.Request) {
	p, err := h.surveys.Preview(r.Context(), actorOf(r.Context()), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, p, err)
}

func (h *apiHandler) handleStartSurvey(w http.ResponseWriter, r *http.Request) {
	s, err := h.surveys.Start(r.Context(), actorOf(r.Context()), r.PathValue("id"), parseExpectedVersion(r.Header.Get("If-Match"), 0))
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *apiHandler) handleRemindSurvey(w http.ResponseWriter, r *http.Request) {
	s, err := h.surveys.Remind(r.Context(), actorOf(r.Context()), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *apiHandler) handleCloseSurvey(w http.ResponseWriter, r *http.Request) {
	s, err := h.surveys.Close(r.Context(), actorOf(r.Context()), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *apiHandler) handleSurveyResults(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	res, err := h.surveys.Results(r.Context(), actorOf(r.Context()), r.PathValue("id"), r.URL.Query().Get("status"), limit, offset)
	h.respond(w, r, http.StatusOK, res, err)
}

func (h *apiHandler) handleSurveyCSV(w http.ResponseWriter, r *http.Request) {
	var out bytes.Buffer
	if err := h.surveys.WriteCSV(r.Context(), actorOf(r.Context()), r.PathValue("id"), &out); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="survey.csv"`)
	_, _ = w.Write(out.Bytes())
}

func (h *apiHandler) handleDecideProposals(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items  []survey.Proposal `json:"items"`
		Accept bool              `json:"accept"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.surveys.Decide(r.Context(), actorOf(r.Context()), r.PathValue("id"), req.Items, req.Accept))
}

func (h *apiHandler) handleSurveyForm(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	form, err := h.surveys.Form(r.Context(), actorOf(r.Context()), r.URL.Query().Get("survey"), limit, offset)
	h.respond(w, r, http.StatusOK, form, err)
}

func (h *apiHandler) handleSaveSurveyDraft(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Values map[string]any `json:"values"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.surveys.SaveDraft(r.Context(), actorOf(r.Context()), r.PathValue("id"), req.Values))
}

func (h *apiHandler) handleSubmitSurveyItem(w http.ResponseWriter, r *http.Request) {
	var in survey.Submission
	if !h.decodeBody(w, r, &in) {
		return
	}
	err := h.surveys.Submit(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusNoContent, nil, err)
}

func (h *apiHandler) handleForwardSurveyItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID domain.UserID `json:"user_id"`
		Note   string        `json:"note"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	h.respond(w, r, http.StatusNoContent, nil, h.surveys.Forward(r.Context(), actorOf(r.Context()), r.PathValue("id"), req.UserID, req.Note))
}
