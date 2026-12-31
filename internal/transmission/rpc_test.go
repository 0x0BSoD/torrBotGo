package transmission

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"

	"github.com/0x0BSoD/torrBotGo/internal/events"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(&Config{URI: srv.URL, Logger: zap.NewNop(), EventBus: events.New(1)})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const torrentReply = `{"result":"success","arguments":{"torrents":[{"id":1,"hashString":"abc","name":"T","peersConnected":3,
"files":[{"name":"a.mkv","length":10}],"fileStats":[{"wanted":true}]}]}}`

func TestPersistent409IsBounded(t *testing.T) {
	var broken atomic.Bool
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			calls.Add(1)
			w.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = w.Write([]byte(torrentReply))
	})

	broken.Store(true)
	if err := c.updateCache(t.Context()); !errors.Is(err, errSessionRejected) {
		t.Fatalf("got %v, want errSessionRejected", err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("got %d requests, want 2", n)
	}
}

func TestSessionRotationAndFiles(t *testing.T) {
	var id atomic.Value
	id.Store("one")
	var fields atomic.Value
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		want := id.Load().(string)
		if r.Header.Get(sessionHeader) != want {
			w.Header().Set(sessionHeader, want)
			w.WriteHeader(http.StatusConflict)
			return
		}
		var q struct{ Arguments struct{ Fields []string } }
		_ = json.NewDecoder(r.Body).Decode(&q)
		fields.Store(q.Arguments.Fields)
		_, _ = w.Write([]byte(torrentReply))
	})

	id.Store("two")
	if err := c.updateCache(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := fields.Load().([]string); slices.Contains(got, "files") || slices.Contains(got, "pieces") {
		t.Fatalf("poll asks for heavy fields: %v", got)
	}

	files, err := c.GetFiles("abc")
	if err != nil || len(files) != 1 || files[0].Name != "a.mkv" || !files[0].Downloading {
		t.Fatalf("files = %+v, err = %v", files, err)
	}
	if d, err := c.Details("abc"); err != nil || d.Peers != 3 {
		t.Fatalf("details = %+v, err = %v", d, err)
	}
	if _, err := c.GetFiles("gone"); !errors.Is(err, ErrorTorrentNotFound) {
		t.Fatalf("got %v, want ErrorTorrentNotFound", err)
	}
	if err := c.StartStop("gone", "start"); !errors.Is(err, ErrorTorrentNotFound) {
		t.Fatalf("got %v, want ErrorTorrentNotFound", err)
	}
}
