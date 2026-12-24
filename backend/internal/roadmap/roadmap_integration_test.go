//go:build integration

package roadmap

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

func TestPostgresRoadmapIntegration(t *testing.T) {
	ctx := context.Background()
	repo, err := store.NewPostgresStore(ctx, os.Getenv("TEST_DATABASE_URL"))
	require.NoError(t, err)
	defer repo.Close()
	w := world{t: t, ctx: ctx, repo: repo, svc: NewService(repo)}
	name := "roadmap-" + uuid.NewString()
	require.NoError(t, repo.EnsureUser(ctx, domain.User{ID: domain.UserID(uuid.NewString()), Email: name + "@example.org", DisplayName: "Architect", PasswordHash: "x", Roles: []domain.Role{domain.RoleArchitect}, IsActive: true}))
	user, err := repo.GetUserByEmail(ctx, name+"@example.org")
	require.NoError(t, err)
	actor := tasks.Actor{ID: user.ID, Email: user.Email, Role: domain.RoleArchitect}

	old, consumer := w.app(name+" old", domain.LifecycleActive, nil), w.app(name+" user", domain.LifecycleActive, nil)
	relation := w.relate(consumer, "DEPENDS_ON_APP", old)
	day := tasks.Day(time.Now().AddDate(0, 1, 0))
	sc, err := w.svc.CreateScenario(ctx, actor, ScenarioInput{Name: &name, TargetDate: &day, EditorIDs: &[]domain.UserID{actor.ID}})
	require.NoError(t, err)
	assert.Len(t, sc.Editors, 1)
	kind := domain.ChangeIntroduce
	draft, err := w.svc.AddToScenario(ctx, actor, sc.ID, ChangeInput{Kind: &kind, EffectiveDate: &day, Payload: &domain.ChangePayload{
		Name: name + " new", Type: "Application", ElementTypeID: old.ElementTypeID, Attributes: old.Attributes,
		AddRelations: []domain.PlannedRelation{{RelationType: "DEPENDS_ON_APP", TargetID: consumer.ID}},
	}})
	require.NoError(t, err)
	_, err = w.svc.AddToScenario(ctx, actor, sc.ID, input(domain.ChangeReplace, old.ID, day, draft.Target.ID))
	require.NoError(t, err)
	columns, err := w.svc.Compare(ctx, actor, []string{ColumnToday, sc.ID}, "")
	require.NoError(t, err)
	assert.Len(t, columns[1].KPIs, len(columns[0].KPIs))

	copyName := name + " copy"
	variant, err := w.svc.CreateScenario(ctx, actor, ScenarioInput{Name: &copyName, CopyOf: sc.ID})
	require.NoError(t, err)
	assert.Equal(t, 2, variant.Changes)
	require.NoError(t, w.svc.DeleteScenario(ctx, actor, variant.ID))

	status := domain.ScenarioInReview
	_, err = w.svc.UpdateScenario(ctx, actor, sc.ID, ScenarioInput{Status: &status})
	require.NoError(t, err)
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() { _, results[i] = w.svc.Approve(ctx, actor, sc.ID, 0) })
	}
	wg.Wait()
	assert.True(t, (results[0] == nil) != (results[1] == nil), "%v", results)
	sc, err = w.svc.Scenario(ctx, actor, sc.ID)
	require.NoError(t, err)
	require.NotNil(t, sc.InitiativeID)
	assert.Equal(t, "Planned", w.get(*sc.InitiativeID).Text(domain.InitiativeStatus))

	changes, err := w.svc.InitiativeChanges(ctx, *sc.InitiativeID)
	require.NoError(t, err)
	require.Len(t, changes, 2)
	for _, ch := range changes {
		if ch.Kind != domain.ChangeReplace {
			continue
		}
		// A move that fails rolls back everything.
		_, err = w.svc.Complete(ctx, actor, ch.ID, Completion{Relations: []Move{{RelationID: relation.ID}, {RelationID: domain.RelationID(uuid.NewString())}}})
		require.Error(t, err)
		assert.Equal(t, old.Version, w.get(old.ID).Version)
		_, err = w.svc.Complete(ctx, actor, ch.ID, Completion{Relations: []Move{{RelationID: relation.ID}}})
		require.NoError(t, err)
		assert.Equal(t, domain.LifecycleEndOfLife, w.get(old.ID).LifecyclePhase)
		assert.Equal(t, domain.LifecycleActive, w.get(ch.Successors[0].ID).LifecyclePhase)
	}
	relations, err := repo.ListRelations(ctx, old.ID)
	require.NoError(t, err)
	assert.Empty(t, relations)

	invalid := w.get(old.ID)
	invalid.LifecycleDates = map[string]string{"active": "2030-01-01", "phase_out": "2029-01-01"}
	_, err = repo.UpdateComponent(ctx, invalid, invalid.Version, "test", "")
	assert.ErrorIs(t, err, domain.ErrValidation)
}
