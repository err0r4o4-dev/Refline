//go:build integration

package database

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/webhook"
	"refline/backend/migrations"
)

const (
	discordHook = "https://discord.com/api/webhooks/" + "123456789012345678/discordSecret_discordSecret"
	slackHook   = "https://hooks.slack.com/services/" + "T0ABC123/B0ABC123/slackSecretslackSecret"
)

// fixtureChat answers for Discord and Slack. Nothing reaches the network.
type fixtureChat struct {
	lock    sync.Mutex
	status  int
	header  http.Header
	delay   time.Duration
	hook    func()
	hosts   []string
	message []string
}

func (c *fixtureChat) RoundTrip(r *http.Request) (*http.Response, error) {
	content, _ := io.ReadAll(r.Body)
	var body struct{ Content, Text string }
	json.Unmarshal(content, &body)
	c.lock.Lock()
	c.hosts, c.message = append(c.hosts, r.URL.Host), append(c.message, body.Content+body.Text)
	status, header, delay, hook := c.status, c.header, c.delay, c.hook
	c.hook = nil
	c.lock.Unlock()
	if hook != nil {
		hook()
	}
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("ok"))}, nil
}

func (c *fixtureChat) reset(status int) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.status, c.header, c.delay, c.hook, c.hosts, c.message = status, http.Header{}, 0, nil, nil, nil
}

func (c *fixtureChat) sent() []string {
	c.lock.Lock()
	defer c.lock.Unlock()
	return append([]string{}, c.message...)
}

func TestNotificationsDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_NOTIFICATION_TEST_DATABASE_URL")
	chat := &fixtureChat{status: 204}
	cipher, err := auth.NewTokenCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	service := notify.NewService(f.pool, cipher, notify.NewSender(chat), logger).WithSharedLimit(middleware.NewSharedLimit(f.pool))
	router := f.router.(chi.Router)
	service.Register(router, auth.NewHandler(f.auth, false, logger).Require)
	f.service.WithNotifications(service)
	webhook.NewHandler(f.pool, f.secret, logger).WithNotifications(service).Register(router)
	base := "workspaces/" + f.space.String() + "/notifications"
	deliveries := func(where string, args ...any) int {
		return f.count("SELECT count(*) FROM notification_deliveries WHERE "+where, args...)
	}
	// setup removes earlier channels and connects both providers for the given events.
	setup := func(t *testing.T, events string) {
		t.Helper()
		f.t, f.owner.t, f.member.t, f.viewer.t = t, t, t, t
		chat.reset(204)
		f.exec("DELETE FROM notification_channels")
		f.exec("DELETE FROM request_rate_limits")
		for provider, hook := range map[string]string{"discord": discordHook, "slack": slackHook} {
			f.owner.call("PUT", base+"/"+provider, `{"url":"`+hook+`","events":`+events+`,"enabled":true}`, 200)
		}
	}
	mergeHTTP := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		f.member.call("POST", "branches/"+id.String()+"/merge", `{"method":"merge","head_sha":"`+headSHA+`","commit_title":"Merge login","commit_message":"Summary of changes"}`, 200, "Idempotency-Key", uuid.NewString())
	}
	suite := func(conclusion, head string, repo int64) string {
		return fmt.Sprintf(`{"action":"completed","installation":{"id":11},"repository":{"id":%d},"check_suite":{"head_sha":"%s","conclusion":"%s"}}`, repo, head, conclusion)
	}

	t.Run("migration can be rolled back and applied again", func(t *testing.T) {
		db, err := sql.Open("pgx", f.pool.Config().ConnString())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		f.exec("INSERT INTO request_rate_limits(scope,subject,window_start,request_count) VALUES('notification_test',$1,now(),1)", f.space)
		if _, err := migrator.DownTo(f.ctx, 14); err != nil {
			t.Fatal("rollback", err)
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal("reapply", err)
		}
		f.pool.Reset()
	})

	t.Run("only owners and admins manage channels", func(t *testing.T) {
		f.owner.t, f.member.t, f.viewer.t, f.outsider.t = t, t, t, t
		body := `{"url":"` + discordHook + `","events":["merged"],"enabled":true}`
		for _, who := range []client{f.member, f.viewer} {
			who.call("GET", base, "", 403)
			who.call("PUT", base+"/discord", body, 403)
			who.call("POST", base+"/discord/test", "", 403)
			who.call("DELETE", base+"/discord", "", 403)
		}
		f.outsider.call("GET", base, "", 404)
		f.outsider.call("PUT", base+"/discord", body, 404)
		f.outsider.call("DELETE", base+"/discord", "", 404)
		f.owner.call("PUT", base+"/discord", body, 403, "X-CSRF-Token", "")
		if f.count("SELECT count(*) FROM notification_channels") != 0 {
			t.Fatal("a denied request stored a channel")
		}
		f.exec("UPDATE workspace_members SET role='admin' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		defer f.exec("UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		f.member.call("PUT", base+"/discord", body, 200)
	})

	t.Run("validates input", func(t *testing.T) {
		f.owner.t = t
		f.exec("DELETE FROM notification_channels")
		for _, body := range []string{``, `null`, `{}`, `{"events":[],"enabled":true}`, `{"url":null,"events":[],"enabled":true}`, `{"url":"` + slackHook + `","events":[],"enabled":true}`, `{"url":"https://evil.test/","events":[],"enabled":true}`,
			`{"url":"` + discordHook + `","events":null,"enabled":true}`, `{"url":"` + discordHook + `","enabled":true}`, `{"url":"` + discordHook + `","events":[]}`, `{"url":"` + discordHook + `","events":["deleted"],"enabled":true}`,
			`{"url":"` + discordHook + `","events":["merged","merged"],"enabled":true}`, `{"url":"` + discordHook + `","events":[],"enabled":true,"id":"x"}`} {
			want := 400
			if body == `{"events":[],"enabled":true}` {
				want = 404 // Nothing is saved yet, so there is no URL to keep.
			}
			f.owner.call("PUT", base+"/discord", body, want)
		}
		f.owner.call("PUT", base+"/teams", `{"url":"`+discordHook+`","events":[],"enabled":true}`, 404)
		f.owner.call("DELETE", base+"/discord", "", 404)
		f.owner.call("POST", base+"/discord/test", "", 404)
	})

	t.Run("keeps the URL secret", func(t *testing.T) {
		setup(t, `["merged"]`)
		list := f.owner.call("GET", base, "", 200)
		changed := f.owner.call("PUT", base+"/discord", `{"events":["conflict","merged"],"enabled":false}`, 200)
		tested := f.owner.call("POST", base+"/discord/test", "", 200)
		if item := decode[notify.Channel](t, changed); item.Enabled || strings.Join(item.Events, ",") != "merged,conflict" {
			t.Fatalf("channel = %+v", item)
		}
		if result := decode[notify.TestResult](t, tested); result.Result != "sent" || result.Channel.Enabled {
			t.Fatalf("test = %+v", result)
		}
		var sealed, other []byte
		f.pool.QueryRow(f.ctx, "SELECT sealed_url FROM notification_channels WHERE provider='discord'").Scan(&sealed)
		var id uuid.UUID
		f.pool.QueryRow(f.ctx, "SELECT id, sealed_url FROM notification_channels WHERE provider='slack'").Scan(&id, &other)
		if len(sealed) == 0 || bytes.Contains(sealed, []byte("discord")) {
			t.Fatal("the URL is not encrypted")
		}
		if _, err := cipher.Open(id, "notification_url", sealed); err == nil {
			t.Fatal("the URL is not bound to its channel")
		}
		var metadata string
		f.pool.QueryRow(f.ctx, "SELECT string_agg(metadata::text,'') FROM activity_logs WHERE resource_type='notification'").Scan(&metadata)
		if !strings.Contains(metadata, "discord") {
			t.Fatal("the change was not recorded")
		}
		for name, text := range map[string]string{"list": string(list), "save": string(changed), "test": string(tested), "activity": metadata, "logs": logs.String()} {
			if strings.Contains(text, "Secret") || strings.Contains(text, "123456789012345678") || strings.Contains(text, "sealed") {
				t.Fatalf("%s discloses the URL", name)
			}
		}
	})

	t.Run("a merge is announced once by Refline and the webhook", func(t *testing.T) {
		setup(t, `["merged"]`)
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		mergeHTTP(t, id)
		messages := chat.sent()
		if len(messages) != 2 || deliveries("status='sent' AND attempts=1") != 2 {
			t.Fatalf("messages = %q", messages)
		}
		for _, text := range messages {
			if !strings.Contains(text, "Merged") || !strings.Contains(text, "Login") || !strings.Contains(text, fmt.Sprintf("<https://github.com/acme/api/pull/%d>", number)) || !strings.Contains(text, fmt.Sprintf("-%03d", f.tasks)) {
				t.Fatalf("message = %q", text)
			}
		}
		now := time.Now().UTC()
		e := pullEvent{action: "closed", head: fmt.Sprintf("feature/%03d-login", f.tasks), base: "main", state: "closed", merged: true, mergedBy: 1, sha: headSHA, number: number, installation: 11, repo: 101, headRepo: 101, created: now, updated: now.Add(time.Minute)}
		f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
		if len(chat.sent()) != 2 {
			t.Fatal("the merge was announced twice")
		}
		// A merge that only the webhook reports is announced too.
		f.branch(t)
		e.head, e.number = fmt.Sprintf("feature/%03d-login", f.tasks), 7001
		f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
		if len(chat.sent()) != 4 {
			t.Fatalf("messages = %q", chat.sent())
		}
	})

	t.Run("nothing is sent for events that are off", func(t *testing.T) {
		setup(t, `[]`)
		id := f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		f.exec("UPDATE notification_channels SET events='{merged}', enabled=false")
		id = f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		if len(chat.sent()) != 0 || deliveries("true") != 0 {
			t.Fatal("an event that is off was sent")
		}
	})

	t.Run("a conflict is announced once per head", func(t *testing.T) {
		setup(t, `["conflict"]`)
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		no := false
		f.pulls.mergeable = &no
		path := "branches/" + id.String() + "/merge"
		f.viewer.call("GET", path, "", 200)
		f.viewer.call("GET", path+"?changes=false", "", 200)
		if messages := chat.sent(); len(messages) != 2 || !strings.Contains(messages[0], "Merge conflict") {
			t.Fatalf("messages = %q", messages)
		}
		f.pulls.lock.Lock()
		f.pulls.pulls[number].HeadSHA, f.pulls.pulls[number].UpdatedAt = refSHA, time.Now()
		f.pulls.lock.Unlock()
		f.viewer.call("GET", path, "", 200)
		if len(chat.sent()) != 4 {
			t.Fatal("a conflict of a new head was not announced")
		}
	})

	t.Run("failed CI is announced once per head of an open pull request", func(t *testing.T) {
		setup(t, `["ci_failed"]`)
		id := f.branch(t)
		check := func(conclusion, head string, repo int64, want int) {
			t.Helper()
			f.deliver("check_suite", uuid.NewString(), suite(conclusion, head, repo), f.secret, 202)
			if got := len(chat.sent()); got != want {
				t.Fatalf("%s: %d messages, want %d", conclusion, got, want)
			}
		}
		f.exec("UPDATE pull_requests SET state='closed' WHERE state='open'") // Earlier tests used the same head.
		check("failure", headSHA, 101, 0)
		f.open(t, id)
		check("success", headSHA, 101, 0)
		check("failure", refSHA, 101, 0)
		check("failure", headSHA, 202, 0)
		check("failure", headSHA, 101, 2)
		check("timed_out", headSHA, 101, 2)
		f.deliver("check_suite", uuid.NewString(), suite("failure", "main", 101), f.secret, 400)
	})

	t.Run("a failing provider never changes the merge", func(t *testing.T) {
		setup(t, `["merged"]`)
		chat.reset(500)
		id := f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		if deliveries("status='pending' AND attempts=1 AND next_attempt_at BETWEEN now()+interval '50 seconds' AND now()+interval '61 seconds'") != 2 {
			t.Fatal("a failed delivery was not scheduled again")
		}
		service.Flush(f.ctx)
		if len(chat.sent()) != 2 {
			t.Fatal("a delivery was repeated too early")
		}
		for range 3 {
			f.exec("UPDATE notification_deliveries SET next_attempt_at=now()")
			service.Flush(f.ctx)
		}
		if len(chat.sent()) != 6 || deliveries("status='failed' AND attempts=3") != 2 || f.count("SELECT count(*) FROM notification_channels WHERE enabled") != 2 {
			t.Fatalf("%d attempts", len(chat.sent()))
		}

		setup(t, `["merged"]`)
		chat.delay = time.Minute
		id = f.branch(t)
		f.open(t, id)
		started := time.Now()
		mergeHTTP(t, id)
		if took := time.Since(started); took > 3500*time.Millisecond || deliveries("status='pending'") != 2 {
			t.Fatalf("a slow provider held the response for %s", took)
		}
	})

	t.Run("respects Retry-After and the age limit", func(t *testing.T) {
		setup(t, `["merged"]`)
		chat.reset(429)
		chat.header = http.Header{"Retry-After": {"600"}}
		id := f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		if deliveries("status='pending' AND next_attempt_at > now()+interval '9 minutes'") != 2 {
			t.Fatal("Retry-After was ignored")
		}
		f.exec("UPDATE notification_deliveries SET next_attempt_at=now(), created_at=now()-interval '25 hours' WHERE channel_id=(SELECT id FROM notification_channels WHERE provider='slack')")
		f.exec("UPDATE notification_deliveries SET next_attempt_at=now() WHERE channel_id=(SELECT id FROM notification_channels WHERE provider='discord')")
		chat.reset(204)
		service.Flush(f.ctx)
		if len(chat.sent()) != 1 || deliveries("status='failed'") != 1 || deliveries("status='sent'") != 1 {
			t.Fatal("an old delivery was sent or left open")
		}
		f.exec("UPDATE notification_deliveries SET created_at=now()-interval '31 days' WHERE status='failed'")
		f.exec("UPDATE notification_deliveries SET status='pending', attempts=0, next_attempt_at=now() WHERE status='sent'")
		service.Flush(f.ctx)
		if deliveries("true") != 1 {
			t.Fatal("an expired delivery was kept")
		}
	})

	t.Run("turns off a channel whose URL no longer works", func(t *testing.T) {
		for status, reason := range map[int]string{401: "denied", 403: "denied", 404: "gone", 410: "gone"} {
			setup(t, `["merged"]`)
			chat.reset(status)
			id := f.branch(t)
			f.open(t, id)
			mergeHTTP(t, id)
			if f.count("SELECT count(*) FROM notification_channels WHERE NOT enabled AND disabled_reason=$1", reason) != 2 || deliveries("status='failed'") != 2 {
				t.Fatalf("%d did not turn the channels off", status)
			}
		}
		f.owner.call("PUT", base+"/slack", `{"events":[],"enabled":false}`, 200)
		if f.count("SELECT count(*) FROM notification_channels WHERE disabled_reason IS NOT NULL") != 2 {
			t.Fatal("the reason was lost although the URL did not change")
		}
		item := decode[notify.Channel](t, f.owner.call("PUT", base+"/slack", `{"events":[],"enabled":true}`, 200))
		if !item.Enabled || item.DisabledReason != nil {
			t.Fatalf("channel = %+v", item)
		}
		// The answer to an old URL arrives after an admin saved a new one.
		setup(t, `[]`)
		chat.reset(404)
		chat.hook = func() {
			f.owner.send("PUT", base+"/discord", `{"url":"`+discordHook+`x","events":[],"enabled":true}`)
		}
		if result := decode[notify.TestResult](t, f.owner.call("POST", base+"/discord/test", "", 200)); result.Result != "failed" || !result.Channel.Enabled {
			t.Fatalf("test = %+v", result)
		}
		if result := decode[notify.TestResult](t, f.owner.call("POST", base+"/discord/test", "", 200)); result.Result != "disabled" || *result.Channel.DisabledReason != "gone" {
			t.Fatalf("test = %+v", result)
		}
		f.exec("UPDATE notification_channels SET sealed_url=decode(repeat('00',40),'hex'), enabled=true, disabled_reason=NULL WHERE provider='slack'")
		if result := decode[notify.TestResult](t, f.owner.call("POST", base+"/slack/test", "", 200)); result.Result != "disabled" || *result.Channel.DisabledReason != "unreadable" {
			t.Fatalf("test = %+v", result)
		}
	})

	t.Run("limits test messages per workspace", func(t *testing.T) {
		setup(t, `[]`)
		for time.Now().Second() > 55 {
			time.Sleep(time.Second)
		}
		for i := range 6 {
			want := 200
			if i == 5 {
				want = 429
			}
			f.owner.call("POST", base+"/"+[]string{"discord", "slack"}[i%2]+"/test", "", want)
		}
		if len(chat.sent()) != 5 {
			t.Fatalf("%d test messages", len(chat.sent()))
		}
	})

	t.Run("instances do not send the same delivery together", func(t *testing.T) {
		setup(t, `["merged"]`)
		id := f.branch(t)
		f.open(t, id)
		if _, err := f.merge(id); err != nil { // Without the HTTP handler, nothing is sent yet.
			t.Fatal(err)
		}
		short, cancel := context.WithTimeout(f.ctx, 2*time.Second)
		service.Flush(short)
		cancel()
		service.Flush(short)
		if len(chat.sent()) != 0 {
			t.Fatal("a request without time left must not send")
		}
		chat.delay = 50 * time.Millisecond
		var group sync.WaitGroup
		for range 5 {
			group.Go(func() { service.Flush(f.ctx) })
		}
		group.Wait()
		if len(chat.sent()) != 2 {
			t.Fatalf("%d messages", len(chat.sent()))
		}
	})

	t.Run("removing a channel during a merge does not undo the merge", func(t *testing.T) {
		setup(t, `["merged"]`)
		id := f.branch(t)
		f.open(t, id)
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx)
		if _, err := tx.Exec(f.ctx, "DELETE FROM notification_channels WHERE provider='discord'"); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			result, err := f.merge(id)
			if err == nil && result.Action.Status != "succeeded" {
				err = fmt.Errorf("merge = %+v", result.Action)
			}
			done <- err
		}()
		for f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") == 0 {
			select {
			case err := <-done:
				t.Fatal("the merge did not meet the removal", err)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if err := tx.Commit(f.ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil || deliveries("true") != 1 {
			t.Fatal("the removal changed the merge or kept a delivery", err)
		}
	})

	t.Run("slow providers do not block other webhook deliveries", func(t *testing.T) {
		setup(t, `["merged"]`)
		f.exec(`INSERT INTO notification_deliveries (id, workspace_id, channel_id, dedupe_key, event, payload)
			SELECT uuidv7(), c.workspace_id, c.id, 'merged:' || n, 'merged', '{}' FROM notification_channels c, generate_series(1,18) n`)
		chat.delay = time.Minute
		var group sync.WaitGroup
		defer group.Wait()
		for range 8 {
			group.Go(func() { f.deliver("check_suite", uuid.NewString(), suite("failure", refSHA, 999), f.secret, 202) })
		}
		for started := time.Now(); len(chat.sent()) < 32; time.Sleep(5 * time.Millisecond) {
			if time.Since(started) > 1500*time.Millisecond {
				t.Fatalf("only %d messages are being sent", len(chat.sent()))
			}
		}
		f.deliver("check_suite", uuid.NewString(), suite("failure", refSHA, 999), f.secret, 202)
	})

	t.Run("a waiting message is not sent after its event is turned off", func(t *testing.T) {
		setup(t, `["merged"]`)
		chat.reset(500)
		id := f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		f.owner.call("PUT", base+"/discord", `{"events":["conflict"],"enabled":true}`, 200)
		f.exec("UPDATE notification_deliveries SET next_attempt_at=now()")
		chat.reset(204)
		service.Flush(f.ctx)
		if len(chat.sent()) != 1 {
			t.Fatalf("messages = %q", chat.sent())
		}
	})

	t.Run("old messages are removed although nothing is waiting", func(t *testing.T) {
		setup(t, `["merged"]`)
		id := f.branch(t)
		f.open(t, id)
		mergeHTTP(t, id)
		f.exec("UPDATE notification_deliveries SET created_at=now()-interval '31 days'")
		notify.NewService(f.pool, cipher, notify.NewSender(chat), logger).Flush(f.ctx)
		if deliveries("true") != 0 {
			t.Fatal("old deliveries were kept")
		}
	})

	t.Run("removing a channel removes its deliveries", func(t *testing.T) {
		setup(t, `["merged"]`)
		id := f.branch(t)
		f.open(t, id)
		if _, err := f.merge(id); err != nil {
			t.Fatal(err)
		}
		f.owner.call("DELETE", base+"/discord", "", 204)
		if deliveries("true") != 1 {
			t.Fatal("deliveries of a removed channel remain")
		}
		f.exec("UPDATE workspaces SET archived_at=now() WHERE id=$1", f.space)
		defer f.exec("UPDATE workspaces SET archived_at=NULL WHERE id=$1", f.space)
		service.Flush(f.ctx)
		if len(chat.sent()) != 0 {
			t.Fatal("an archived workspace sent a message")
		}
		if err := notify.Enqueue(f.ctx, sqlc.New(f.pool), "conflict", uuid.Nil); err != nil {
			t.Fatal(err)
		}
	})
}
