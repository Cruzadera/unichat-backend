package bridges

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rs/zerolog"
	"go.mau.fi/mautrix-telegram/pkg/connector"
	"go.mau.fi/mautrix-telegram/pkg/gotd/bin"
	gotd "go.mau.fi/mautrix-telegram/pkg/gotd/telegram"
	"go.mau.fi/mautrix-telegram/pkg/gotd/tg"
	"go.mau.fi/util/dbutil"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/commands"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/config"
	"github.com/whyyor/tuimessenger/internal/matrixconn"
	"github.com/whyyor/tuimessenger/internal/media"
	"github.com/whyyor/tuimessenger/internal/store"
	"github.com/whyyor/tuimessenger/internal/typing"
)

// fakeInvoker answers Telegram calls with a canned reply.
type fakeInvoker struct {
	requests []*tg.MessagesSearchRequest
	reply    tg.MessagesMessagesClass
	err      error
}

func (f *fakeInvoker) Invoke(_ context.Context, input bin.Encoder, output bin.Decoder) error {
	req, ok := input.(*tg.MessagesSearchRequest)
	if !ok {
		return errors.New("unexpected request")
	}
	f.requests = append(f.requests, req)
	if f.err != nil {
		return f.err
	}
	var buf bin.Buffer
	if err := f.reply.Encode(&buf); err != nil {
		return err
	}
	return output.Decode(&buf)
}

func pinBridge(t *testing.T) (*bridgev2.Bridge, *bridgev2.Portal) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "store.db"), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	med, err := media.New(filepath.Join(dir, "media"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := dbutil.NewFromConfig("tuimessenger", dbutil.Config{PoolConfig: dbutil.PoolConfig{
		Type: "sqlite3-fk-wal", URI: "file:" + filepath.Join(dir, "bridge.db") + "?_txlock=immediate", MaxOpenConns: 5,
	}}, dbutil.ZeroLogger(zerolog.Nop()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cfg := &config.Config{}
	cfg.Telegram.APIID, cfg.Telegram.APIHash = 1, "synthetic"
	network, err := New("telegram", cfg)
	if err != nil {
		t.Fatal(err)
	}
	conn := matrixconn.New(zerolog.Nop(), st, med, typing.New(), "telegram", "test", "@you:test")
	br := bridgev2.NewBridge("telegram", db, zerolog.Nop(), &network.Config, conn, network.Connector, commands.NewProcessor)
	if err = br.DB.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	br.BackgroundCtx = ctx // set by Start, which would connect
	portal, err := br.GetPortalByKey(ctx, networkid.PortalKey{ID: "channel:100", Receiver: "7"})
	if err != nil {
		t.Fatal(err)
	}
	portal.MXID = "!chat:test"
	if err = portal.Save(ctx); err != nil {
		t.Fatal(err)
	}
	return br, portal
}

func TestSearchTelegramPins(t *testing.T) {
	ctx := context.Background()
	br, portal := pinBridge(t)
	if err := br.DB.Ghost.Insert(ctx, &database.Ghost{ID: "1"}); err != nil {
		t.Fatal(err)
	}
	err := br.DB.Message.Insert(ctx, &database.Message{ID: "100.5", MXID: "$bridged", Room: portal.PortalKey, SenderID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	channel := &tg.PeerChannel{ChannelID: 100}
	fake := &fakeInvoker{reply: &tg.MessagesChannelMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 9, PeerID: channel, Date: 90, Media: &tg.MessageMediaPhoto{}, Out: true, FromID: &tg.PeerUser{UserID: 7}},
			&tg.Message{ID: 5, PeerID: channel, Date: 50, Message: "rules", FromID: &tg.PeerUser{UserID: 1}},
			&tg.Message{ID: 2, PeerID: channel, Date: 20, Message: "news"},
			&tg.MessageEmpty{ID: 1},
		},
		Users: []tg.UserClass{&tg.User{ID: 1, FirstName: "Ada", LastName: "L"}},
		Chats: []tg.ChatClass{&tg.Channel{ID: 100, Title: "The group", Photo: &tg.ChatPhotoEmpty{}}},
	}}
	peer := &tg.InputPeerChannel{ChannelID: 100, AccessHash: 3}
	pins, err := searchTelegramPins(ctx, br, portal, tg.NewClient(fake), peer, 0, "Me")
	if err != nil {
		t.Fatal(err)
	}
	unbridged := func(msgID networkid.MessageID) string {
		return string(br.Matrix.GenerateDeterministicEventID(portal.MXID, portal.PortalKey, msgID, ""))
	}
	got := store.PinnedContentOf(pins).Details
	want := []store.Pin{
		{SenderName: "The group", Body: "news", Timestamp: 20000},
		{EventID: "$bridged", SenderName: "Ada L", Body: "rules", Timestamp: 50000},
		{SenderName: "Me", Body: "Photo", Timestamp: 90000},
	}
	want[0].EventID, want[2].EventID = id.EventID(unbridged("100.2")), id.EventID(unbridged("100.9"))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pins = %+v\nwant %+v", got, want)
	}
	req := fake.requests[0]
	if _, ok := req.Filter.(*tg.InputMessagesFilterPinned); !ok || req.Limit != 100 || req.TopMsgID != 0 ||
		!reflect.DeepEqual(req.Peer, peer) {
		t.Errorf("request = %+v", req)
	}

	// A forum topic only asks for its own pins; the general topic is number 1.
	if _, err = searchTelegramPins(ctx, br, portal, tg.NewClient(fake), peer, 42, "Me"); err != nil {
		t.Fatal(err)
	}
	portal.Metadata.(*connector.PortalMetadata).IsForumGeneral = true
	if _, err = searchTelegramPins(ctx, br, portal, tg.NewClient(fake), peer, 0, "Me"); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 3 || fake.requests[1].TopMsgID != 42 || fake.requests[2].TopMsgID != 1 {
		t.Errorf("topic requests = %+v", fake.requests)
	}

	fake.err = errors.New("flood")
	if _, err = searchTelegramPins(ctx, br, portal, tg.NewClient(fake), peer, 0, "Me"); err == nil {
		t.Error("a failed search must not look like no pins")
	}
}

// The connector keeps its Telegram client private and we read it by name: an update that renames it must fail here.
func TestTelegramClientField(t *testing.T) {
	field, ok := reflect.TypeFor[connector.TelegramClient]().FieldByName("client")
	if !ok || field.Type != reflect.TypeFor[*gotd.Client]() {
		t.Fatalf("connector.TelegramClient.client changed: %v %v", ok, field.Type)
	}
	if client, err := telegramAPIClient(&connector.TelegramClient{}); err == nil || client != nil {
		t.Errorf("a client that isn't set up: %v %v", client, err)
	}
}
