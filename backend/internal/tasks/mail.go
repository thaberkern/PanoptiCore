package tasks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const (
	lockOutbox  = "email-outbox"
	digestHour  = 6
	maxAttempts = 10
	keepSent    = 30 * 24 * time.Hour
	maxLines    = 25
)

// Service runs the regular checks and delivers emails.
type Service struct {
	repo         store.Repository
	logger       *slog.Logger
	mailer       mail.Mailer
	baseURL      string
	sealInterval time.Duration
	checks       []func(context.Context, time.Time) error
	wake         chan struct{}
	now          func() time.Time
}

// NewService uses mailer nil to work without emails. A sealInterval of 0 never breaks Quality Seals.
func NewService(repo store.Repository, logger *slog.Logger, mailer mail.Mailer, baseURL string, sealInterval time.Duration) *Service {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://localhost:5173"
	}
	return &Service{
		repo: repo, logger: logger, mailer: mailer, baseURL: baseURL, sealInterval: sealInterval,
		wake: make(chan struct{}, 1),
		// PostgreSQL rounds to microseconds. A time rounded up would make a new email due only at the next run.
		now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
	}
}

// AddCheck registers a function for the regular check.
func (s *Service) AddCheck(fn func(context.Context, time.Time) error) {
	s.checks = append(s.checks, fn)
}

// MailEnabled reports whether emails can be delivered.
func (s *Service) MailEnabled() bool { return s.mailer != nil }

// Trigger asks for a full check soon.
func (s *Service) Trigger() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Start runs checks and email delivery until ctx is cancelled.
func (s *Service) Start(ctx context.Context) {
	go func() {
		interval := s.sealInterval
		if interval <= 0 {
			interval = time.Hour
		}
		tick := time.NewTicker(min(time.Minute, interval))
		defer tick.Stop()
		var checked time.Time
		for {
			now := s.now()
			if now.Sub(checked) >= interval {
				s.log(ctx, "checking tasks", s.Check(ctx, now))
				checked = now
			}
			s.log(ctx, "delivering emails", s.Deliver(ctx, now))
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				checked = time.Time{}
			case <-tick.C:
			}
		}
	}()
}

func (s *Service) log(ctx context.Context, action string, err error) {
	if err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, action+" failed", slog.String("error", err.Error()))
	}
}

// Check breaks expired Quality Seals, updates tasks and prepares the daily summary.
func (s *Service) Check(ctx context.Context, now time.Time) error {
	var errs []error
	if s.sealInterval > 0 {
		expired, err := s.repo.ProcessQualitySealExpirations(ctx, now)
		errs = append(errs, err)
		if len(expired) > 0 {
			s.logger.InfoContext(ctx, "quality seals expired", slog.Int("count", len(expired)))
		}
	}
	errs = append(errs, Sync(ctx, s.repo, now))
	for _, check := range s.checks {
		errs = append(errs, check(ctx, now))
	}
	if s.MailEnabled() && now.Hour() >= digestHour {
		errs = append(errs, s.digest(ctx, now))
	}
	return errors.Join(errs...)
}

// stage counts the reminders due so far: new, three days before, on the day, then weekly up to three times.
func stage(dueOn string, today time.Time) int {
	due, err := time.Parse(time.DateOnly, dueOn)
	if err != nil {
		return 0
	}
	n := 0
	for _, days := range []int{-3, 0, 7, 14, 21} {
		if !today.Before(due.AddDate(0, 0, days)) {
			n++
		}
	}
	return n
}

// Settings returns the email settings of a user.
func Settings(ctx context.Context, repo store.Repository, id domain.UserID) (domain.NotificationSettings, error) {
	settings, err := store.FirstRow[domain.NotificationSettings](ctx, repo, store.Where{"user_id": id})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.NotificationSettings{UserID: id, DigestEnabled: true, Locale: "en-US"}, nil
	}
	return settings, err
}

// digest prepares one summary per user and day if a task is new, due or overdue.
func (s *Service) digest(ctx context.Context, now time.Time) error {
	today, _ := time.Parse(time.DateOnly, Day(now))
	return s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		open, err := store.Rows[domain.Task](ctx, tx, store.Where{"status": domain.TaskOpen})
		if err != nil {
			return err
		}
		due := map[domain.UserID][]domain.Task{}
		for _, t := range open {
			if t.AssigneeUserID != nil && stage(t.DueOn, today) > t.NotifiedStage {
				due[*t.AssigneeUserID] = append(due[*t.AssigneeUserID], t)
			}
		}
		people, err := People(ctx, tx)
		if err != nil {
			return err
		}
		for id, list := range due {
			settings, err := Settings(ctx, tx, id)
			if err != nil {
				return err
			}
			if !settings.DigestEnabled || !people[id].IsActive {
				continue
			}
			subject, body := s.digestText(people[id], settings.Locale, list, Day(now))
			queued, err := s.queue(ctx, tx, id, "digest", "digest:"+string(id)+":"+Day(now), subject, body, now)
			if err != nil {
				return err
			}
			if !queued {
				continue
			}
			for i := range list {
				list[i].NotifiedStage = stage(list[i].DueOn, today)
			}
			if err := store.PutRows(ctx, tx, list...); err != nil {
				return err
			}
		}
		return nil
	})
}

// queue stores an email once per dedupe key.
func (s *Service) queue(ctx context.Context, repo store.Repository, id domain.UserID, kind, key, subject, body string, now time.Time) (bool, error) {
	existing, err := store.Rows[domain.Email](ctx, repo, store.Where{"dedupe_key": key})
	if err != nil || len(existing) > 0 {
		return false, err
	}
	return true, store.PutRows(ctx, repo, domain.Email{
		ID: uuid.NewString(), UserID: id, Kind: kind, DedupeKey: key, Subject: subject, Body: body, NextAttemptAt: now, CreatedAt: now,
	})
}

func text(locale, en, de string) string {
	if strings.HasPrefix(locale, "de") {
		return de
	}
	return en
}

func (s *Service) digestText(user domain.User, locale string, list []domain.Task, today string) (subject, body string) {
	var b strings.Builder
	fmt.Fprintf(&b, text(locale, "Hello %s,\n\nthese tasks are new, due soon or overdue:\n", "Hallo %s,\n\ndiese Aufgaben sind neu, bald fällig oder überfällig:\n"), user.DisplayName)
	for i, t := range list {
		if i == maxLines {
			fmt.Fprintf(&b, text(locale, "\n… and %d more\n", "\n… und %d weitere\n"), len(list)-maxLines)
			break
		}
		fmt.Fprintf(&b, "\n- %s\n", localTitle(t, locale))
		switch {
		case t.DueOn == "":
		case t.DueOn < today:
			fmt.Fprintf(&b, text(locale, "  Overdue since %s\n", "  Überfällig seit %s\n"), localDay(t.DueOn, locale))
		default:
			fmt.Fprintf(&b, text(locale, "  Due %s\n", "  Fällig am %s\n"), localDay(t.DueOn, locale))
		}
		fmt.Fprintf(&b, "  %s%s\n", s.baseURL, linkOf(t))
	}
	fmt.Fprintf(&b, text(locale,
		"\nAll tasks: %s/tasks\n\nYou can switch off this summary in the menu behind your initials.\n",
		"\nAlle Aufgaben: %s/tasks\n\nDu kannst diese Zusammenfassung im Menü hinter deinen Initialen abschalten.\n"), s.baseURL)
	if len(list) == 1 {
		return text(locale, "PanoptiCore: 1 task needs your attention", "PanoptiCore: 1 Aufgabe für dich"), b.String()
	}
	return fmt.Sprintf(text(locale, "PanoptiCore: %d tasks need your attention", "PanoptiCore: %d Aufgaben für dich"), len(list)), b.String()
}

func localDay(day, locale string) string {
	if t, err := time.Parse(time.DateOnly, day); err == nil && strings.HasPrefix(locale, "de") {
		return t.Format("02.01.2006")
	}
	return day
}

var germanTitles = map[string]string{
	domain.TaskQualitySeal: "Qualitätssiegel bestätigen: ",
	domain.TaskSurvey:      "Umfrage: ",
	domain.TaskRoadmap:     "Lebenszyklusdatum prüfen: ",
}

func localTitle(t domain.Task, locale string) string {
	if german, ok := germanTitles[t.Source]; ok && strings.HasPrefix(locale, "de") {
		if _, name, found := strings.Cut(t.Title, ": "); found {
			return german + name
		}
	}
	return t.Title
}

// linkOf returns the page where a task is done.
func linkOf(t domain.Task) string {
	switch {
	case t.Source == domain.TaskSurvey:
		return "/surveys/" + t.SourceRef + "/answer"
	case t.ComponentID != nil:
		return "/inventory/" + string(*t.ComponentID)
	default:
		return "/tasks"
	}
}

// Remind queues an email about one survey outside of the daily summary.
func (s *Service) Remind(ctx context.Context, tx store.Repository, survey domain.Survey, users []domain.UserID, now time.Time) error {
	if !s.MailEnabled() {
		return nil
	}
	people, err := People(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range users {
		settings, err := Settings(ctx, tx, id)
		if err != nil {
			return err
		}
		if !people[id].IsActive || !settings.DigestEnabled {
			continue
		}
		locale := settings.Locale
		subject := fmt.Sprintf(text(locale, "PanoptiCore: reminder of the survey “%s”", "PanoptiCore: Erinnerung an die Umfrage „%s“"), survey.Title)
		body := fmt.Sprintf(text(locale,
			"Hello %s,\n\nyour answers to the survey “%s” are still missing. It is due on %s.\n\n%s/surveys/%s/answer\n",
			"Hallo %s,\n\nzur Umfrage „%s“ fehlen noch deine Antworten. Sie ist fällig am %s.\n\n%s/surveys/%s/answer\n"),
			people[id].DisplayName, survey.Title, localDay(survey.DueOn, locale), s.baseURL, survey.ID)
		if _, err := s.queue(ctx, tx, id, "survey", "survey:"+survey.ID+":"+string(id)+":"+Day(now), subject, body, now); err != nil {
			return err
		}
	}
	return nil
}

// Deliver sends waiting emails. Each attempt is reserved first, so several instances never send the same email.
func (s *Service) Deliver(ctx context.Context, now time.Time) error {
	if !s.MailEnabled() {
		return nil
	}
	var batch []domain.Email
	err := s.repo.InTx(ctx, lockOutbox, func(tx store.Repository) error {
		all, err := store.Rows[domain.Email](ctx, tx, nil)
		if err != nil {
			return err
		}
		for _, e := range all {
			switch {
			case e.SentAt != nil:
				if now.Sub(*e.SentAt) > keepSent {
					if _, err := store.RemoveRows[domain.Email](ctx, tx, store.Where{"id": e.ID}); err != nil {
						return err
					}
				}
			case e.Attempts < maxAttempts && !e.NextAttemptAt.After(now) && len(batch) < 100:
				e.Attempts++
				e.NextAttemptAt = now.Add(min(24*time.Hour, 5*time.Minute<<e.Attempts))
				batch = append(batch, e)
			}
		}
		return store.PutRows(ctx, tx, batch...)
	})
	if err != nil {
		return err
	}
	for _, e := range batch {
		user, err := s.repo.GetUserByID(ctx, e.UserID)
		if err != nil {
			return err
		}
		e.LastError = ""
		if !user.IsActive {
			e.Attempts, e.LastError = maxAttempts, "user is deactivated"
		} else if err := s.mailer.Send(ctx, mail.Message{To: user.Email, Subject: e.Subject, Body: e.Body}); err != nil {
			e.LastError = err.Error()
			s.logger.WarnContext(ctx, "email was not delivered", slog.String("email_id", e.ID), slog.String("error", err.Error()))
		} else {
			sent := now
			e.SentAt = &sent
		}
		if err := store.PutRows(ctx, s.repo, e); err != nil {
			return err
		}
	}
	return nil
}

// Undelivered is an email that failed, without its content.
type Undelivered struct {
	ID            string    `json:"id"`
	User          *Person   `json:"user"`
	Kind          string    `json:"kind"`
	Attempts      int       `json:"attempts"`
	NextAttemptAt time.Time `json:"next_attempt_at"`
	GivenUp       bool      `json:"given_up"`
	LastError     string    `json:"last_error"`
	CreatedAt     time.Time `json:"created_at"`
}

// Undelivered lists emails with a failed attempt.
func (s *Service) Undelivered(ctx context.Context) ([]Undelivered, error) {
	rows, err := store.Rows[domain.Email](ctx, s.repo, store.Where{"sent_at": nil})
	if err != nil {
		return nil, err
	}
	people, err := People(ctx, s.repo)
	if err != nil {
		return nil, err
	}
	out := []Undelivered{}
	for _, e := range rows {
		if e.LastError != "" {
			out = append(out, Undelivered{
				ID: e.ID, User: PersonOf(people, &e.UserID), Kind: e.Kind, Attempts: e.Attempts, NextAttemptAt: e.NextAttemptAt,
				GivenUp: e.Attempts >= maxAttempts, LastError: e.LastError, CreatedAt: e.CreatedAt,
			})
		}
	}
	return out, nil
}

// Retry sends all failed emails again.
func (s *Service) Retry(ctx context.Context) error {
	now := s.now()
	err := s.repo.InTx(ctx, lockOutbox, func(tx store.Repository) error {
		rows, err := store.Rows[domain.Email](ctx, tx, store.Where{"sent_at": nil})
		if err != nil {
			return err
		}
		for i := range rows {
			if rows[i].LastError != "" {
				rows[i].Attempts, rows[i].NextAttemptAt = 0, now
			}
		}
		return store.PutRows(ctx, tx, rows...)
	})
	if err != nil {
		return err
	}
	return s.Deliver(ctx, now)
}
