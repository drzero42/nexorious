package notify

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/notify/notifytest"
)

type sentPush struct {
	Endpoint string
	Msg      PushMessage
}

// recorderPushSender records pushes; errByEndpoint fails the pushes to an
// endpoint with its error.
type recorderPushSender struct {
	mu            sync.Mutex
	sent          []sentPush
	errByEndpoint map[string]error
}

func (r *recorderPushSender) Push(_ context.Context, sub PushSubscription, msg PushMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, sentPush{Endpoint: sub.Endpoint, Msg: msg})
	return r.errByEndpoint[sub.Endpoint]
}

func (r *recorderPushSender) Sent() []sentPush {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sentPush(nil), r.sent...)
}

func subscribeWorkerPush(t *testing.T, userID, endpoint string) {
	t.Helper()
	if _, err := SubscribePush(context.Background(), testDB, userID, firefoxOnLinuxUA, testPushSubscription(endpoint)); err != nil {
		t.Fatal(err)
	}
}

func runWorker(t *testing.T, w *NotifyWorker, eventID string) {
	t.Helper()
	if err := w.Work(context.Background(), &river.Job[NotifyArgs]{Args: NotifyArgs{EventID: eventID}}); err != nil {
		t.Fatal(err)
	}
}

func TestNotifyWorkerDeliversToPushChannels(t *testing.T) {
	truncateAllTables(t)
	enc := workerEncrypter(t)
	rec := notifytest.NewRecorderSender()
	push := &recorderPushSender{}

	uid := insertWorkerUser(t, "alice", false)
	setWorkerLanguage(t, uid, "auto")
	setWorkerBrowserLanguage(t, uid, "es")
	insertWorkerChannel(t, uid, "phone", "noop://alice", enc)
	subscribeWorkerPush(t, uid, "https://push.example.com/laptop")
	subscribeWorkerPush(t, uid, "https://push.example.com/desktop")
	subscribeWorker(t, uid, TypeSyncFailed)
	eventID := insertWorkerEvent(t, TypeSyncFailed, ScopeUser, &uid, `{"storefront":"steam","error":"x","job_id":"j-9"}`)

	runWorker(t, &NotifyWorker{DB: testDB, Encrypter: enc, Sender: rec, PushSender: push}, eventID)

	if len(rec.Sent()) != 1 {
		t.Fatalf("shoutrrr deliveries = %d, want 1", len(rec.Sent()))
	}
	pushes := push.Sent()
	if len(pushes) != 2 {
		t.Fatalf("push deliveries = %d, want 2", len(pushes))
	}
	for _, p := range pushes {
		// The same localized text as the Shoutrrr channel, plus the link.
		if p.Msg.Title != rec.Sent()[0].Title || p.Msg.Body != rec.Sent()[0].Body {
			t.Errorf("push %+v differs from the shoutrrr text %+v", p.Msg, rec.Sent()[0])
		}
		if p.Msg.URL != "/jobs/j-9" {
			t.Errorf("push link = %q, want /jobs/j-9", p.Msg.URL)
		}
	}
	if pushes[0].Msg.Title == "Sync failed" {
		t.Errorf("push title %q is not in the recipient's language", pushes[0].Msg.Title)
	}
}

func TestNotifyWorkerSkipsPushForUnsubscribedEvent(t *testing.T) {
	truncateAllTables(t)
	enc := workerEncrypter(t)
	push := &recorderPushSender{}

	uid := insertWorkerUser(t, "bob", false)
	subscribeWorkerPush(t, uid, "https://push.example.com/bob")
	eventID := insertWorkerEvent(t, TypeSyncFailed, ScopeUser, &uid, `{}`)

	runWorker(t, &NotifyWorker{DB: testDB, Encrypter: enc, Sender: notifytest.NewRecorderSender(), PushSender: push}, eventID)

	if n := len(push.Sent()); n != 0 {
		t.Fatalf("push deliveries = %d, want 0", n)
	}
}

func TestNotifyWorkerAdminEventPushesToSubscribedAdminsOnly(t *testing.T) {
	truncateAllTables(t)
	enc := workerEncrypter(t)
	push := &recorderPushSender{}

	admin := insertWorkerUser(t, "admin", true)
	quietAdmin := insertWorkerUser(t, "quiet", true)
	user := insertWorkerUser(t, "user", false)
	subscribeWorkerPush(t, admin, "https://push.example.com/admin")
	subscribeWorkerPush(t, quietAdmin, "https://push.example.com/quiet")
	subscribeWorkerPush(t, user, "https://push.example.com/user")
	subscribeWorker(t, admin, TypeAdminBackupFailed)
	subscribeWorker(t, user, TypeAdminBackupFailed)
	eventID := insertWorkerEvent(t, TypeAdminBackupFailed, ScopeAdmin, nil, `{"error":"s3 down"}`)

	runWorker(t, &NotifyWorker{DB: testDB, Encrypter: enc, Sender: notifytest.NewRecorderSender(), PushSender: push}, eventID)

	pushes := push.Sent()
	if len(pushes) != 1 || pushes[0].Endpoint != "https://push.example.com/admin" {
		t.Fatalf("pushes = %+v, want one to the subscribed admin", pushes)
	}
	if pushes[0].Msg.URL != "/admin/backups" {
		t.Errorf("link = %q, want /admin/backups", pushes[0].Msg.URL)
	}
}

func TestNotifyWorkerDeletesGonePushChannelOnly(t *testing.T) {
	truncateAllTables(t)
	enc := workerEncrypter(t)
	push := &recorderPushSender{errByEndpoint: map[string]error{
		"https://push.example.com/gone":   ErrPushGone,
		"https://push.example.com/broken": errors.New("push service answered 500"),
	}}

	uid := insertWorkerUser(t, "carol", false)
	subscribeWorkerPush(t, uid, "https://push.example.com/gone")
	subscribeWorkerPush(t, uid, "https://push.example.com/broken")
	subscribeWorkerPush(t, uid, "https://push.example.com/fine")
	subscribeWorker(t, uid, TypeSyncFailed)
	eventID := insertWorkerEvent(t, TypeSyncFailed, ScopeUser, &uid, `{}`)

	runWorker(t, &NotifyWorker{DB: testDB, Encrypter: enc, Sender: notifytest.NewRecorderSender(), PushSender: push}, eventID)

	if n := len(push.Sent()); n != 3 {
		t.Fatalf("push attempts = %d, want 3", n)
	}
	left, err := ListPushChannels(context.Background(), testDB, uid)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, ch := range left {
		got[ch.Endpoint] = true
	}
	if len(left) != 2 || !got["https://push.example.com/broken"] || !got["https://push.example.com/fine"] {
		t.Fatalf("channels left = %v, want broken and fine", got)
	}
}
