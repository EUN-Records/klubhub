package social_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/db"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/klubhub/dj/api/internal/social"
)

// Each DJ has their own Instagram account and posts. DJ B must not see, change
// or publish DJ A's, even knowing the ids.
func TestSocialIsIsolatedPerTenant(t *testing.T) {
	ctx := context.Background()
	pool, err := db.NewPool(ctx, testPool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := social.NewRepository(pool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// newDJ connects an account whose token expires soon, with a post that is due.
	newDJ := func(name string) (context.Context, uuid.UUID, *social.SocialAccount, *social.ScheduledPost) {
		id := uuid.New()
		_, err := testPool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, name)
		must(err)
		t.Cleanup(func() {
			for _, sql := range []string{
				`DELETE FROM scheduled_posts WHERE tenant_id = $1`, `DELETE FROM social_accounts WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`,
			} {
				if _, err := testPool.Exec(ctx, sql, id); err != nil {
					t.Errorf("%s: %v", sql, err)
				}
			}
		})
		dj := tenantdb.ContextWithTenant(ctx, id)
		soon := time.Now().Add(time.Hour)
		account, err := repo.UpsertAccount(dj, social.SocialAccount{Platform: "instagram", AccountName: name, IgUserID: name, AccessToken: name, TokenExpiry: &soon, Status: "connected"})
		must(err)
		post, err := repo.CreatePost(dj, social.ScheduledPost{AccountID: account.ID, Status: social.PostStatusScheduled, PostType: social.PostTypeFeed, Caption: name, ScheduledAtUTC: time.Now().Add(-time.Hour), TimezoneName: "UTC"})
		must(err)
		return dj, id, account, post
	}
	ctxA, tenantA, accountA, postA := newDJ("DJ A")
	ctxB, tenantB, accountB, postB := newDJ("DJ B")

	_, getPost := repo.GetPost(ctxB, postA.ID)
	_, updatePost := repo.UpdatePost(ctxB, postA.ID, "changed by B", "", time.Now(), "UTC")
	for what, err := range map[string]error{
		"read A's post":            getPost,
		"updated A's post":         updatePost,
		"replaced A's image":       repo.UpdatePostImage(ctxB, postA.ID, "b.jpg"),
		"deleted A's post":         repo.SoftDeletePost(ctxB, postA.ID),
		"retried A's post":         repo.ResetPostForRetry(ctxB, postA.ID),
		"disconnected A's account": repo.UpdateAccountStatus(ctxB, accountA.ID, "disconnected"),
	} {
		if !errors.Is(err, social.ErrNotFound) {
			t.Errorf("B %s: err = %v, want ErrNotFound", what, err)
		}
	}
	// These report no missing row; A's data is compared below.
	must(repo.UpdatePostStatus(ctxB, postA.ID, social.PostStatusFailed, "changed by B"))
	must(repo.DisconnectAccountCascade(ctxB, accountA.ID))
	must(repo.SetNextRetry(ctxB, postA.ID, 3, time.Now()))
	must(repo.UpdateContainerID(ctxB, postA.ID, "changed by B"))
	must(repo.UpdateAccountToken(ctxB, accountA.ID, "changed by B", time.Now()))

	// What the pages and the publish worker read.
	for _, dj := range []struct {
		name    string
		ctx     context.Context
		account *social.SocialAccount
		post    *social.ScheduledPost
	}{{"A", ctxA, accountA, postA}, {"B", ctxB, accountB, postB}} {
		if got, err := repo.GetAccount(dj.ctx); err != nil || !reflect.DeepEqual(got, dj.account) {
			t.Errorf("%s's account = %+v, want %+v, err = %v", dj.name, got, dj.account, err)
		}
		if got, err := repo.ListExpiringAccounts(dj.ctx); err != nil || len(got) != 1 || got[0].ID != dj.account.ID {
			t.Errorf("%s's accounts to refresh = %+v, err = %v", dj.name, got, err)
		}
		if got, err := repo.ListPosts(dj.ctx); err != nil || len(got) != 1 || !reflect.DeepEqual(&got[0], dj.post) {
			t.Errorf("%s's posts = %+v, want %+v, err = %v", dj.name, got, dj.post, err)
		}
		if got, err := repo.ListDuePosts(dj.ctx); err != nil || len(got) != 1 || got[0].ID != dj.post.ID {
			t.Errorf("%s's due posts = %+v, err = %v", dj.name, got, err)
		}
	}

	wantPgError := func(what, code, constraint string, err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
			t.Errorf("%s: err = %v, want %s %s", what, err, code, constraint)
		}
	}
	// Foreign key checks bypass row level security, so the key carries the tenant.
	_, err = repo.CreatePost(ctxB, social.ScheduledPost{AccountID: accountA.ID, Status: social.PostStatusScheduled, PostType: social.PostTypeFeed, ScheduledAtUTC: time.Now(), TimezoneName: "UTC"})
	wantPgError("B posted to A's account", "23503", "scheduled_posts_account_id_fkey", err)
	_, err = pool.Exec(ctxB, `INSERT INTO social_accounts (platform) VALUES ('instagram')`)
	wantPgError("B's second Instagram account", "23505", "social_accounts_platform_unique", err)
	for _, table := range []string{"scheduled_posts", "social_accounts"} {
		_, err := pool.Exec(ctxB, `UPDATE `+table+` SET tenant_id = $1`, tenantA)
		wantPgError(table+": B gave a row to A", "42501", "", err)
		var foreign int
		if err := pool.QueryRow(ctxB, `SELECT count(*) FROM `+table+` WHERE tenant_id <> $1`, tenantB).Scan(&foreign); err != nil || foreign != 0 {
			t.Errorf("%s: B sees %d rows of others, err = %v", table, foreign, err)
		}
	}
}
