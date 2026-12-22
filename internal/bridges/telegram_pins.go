package bridges

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unsafe"

	telegram "go.mau.fi/mautrix-telegram/pkg/connector"
	"go.mau.fi/mautrix-telegram/pkg/connector/ids"
	gotd "go.mau.fi/mautrix-telegram/pkg/gotd/telegram"
	"go.mau.fi/mautrix-telegram/pkg/gotd/tg"
	"maunium.net/go/mautrix/bridgev2"

	"github.com/whyyor/tuimessenger/internal/store"
)

// One page of pins: chats rarely have more.
const maxTelegramPins = 100

// TelegramPins asks Telegram for a chat's pinned messages, including ones older than the history kept here.
func TelegramPins(ctx context.Context, br *bridgev2.Bridge, portal *bridgev2.Portal, owner *bridgev2.User) ([]store.Pin, error) {
	login, _, err := portal.FindPreferredLogin(ctx, owner, false)
	if err != nil {
		return nil, err
	}
	tc, ok := login.Client.(*telegram.TelegramClient)
	if !ok || !tc.IsLoggedIn() {
		return nil, errors.New("not logged in to Telegram")
	}
	client, err := telegramAPIClient(tc)
	if err != nil {
		return nil, err
	}
	peerType, chatID, topicID, err := ids.ParsePortalID(portal.ID)
	if err != nil {
		return nil, err
	}
	var peer tg.InputPeerClass
	switch peerType {
	case ids.PeerTypeChat:
		peer = &tg.InputPeerChat{ChatID: chatID}
	case ids.PeerTypeUser, ids.PeerTypeChannel:
		accessHash, err := tc.ScopedStore.GetAccessHash(ctx, peerType, chatID)
		if err != nil {
			return nil, err
		}
		if peerType == ids.PeerTypeUser {
			peer = &tg.InputPeerUser{UserID: chatID, AccessHash: accessHash}
		} else {
			peer = &tg.InputPeerChannel{ChannelID: chatID, AccessHash: accessHash}
		}
	default:
		return nil, fmt.Errorf("unknown Telegram chat type %q", peerType)
	}
	return searchTelegramPins(ctx, br, portal, client.API(), peer, topicID, login.RemoteName)
}

// searchTelegramPins searches the chat (or forum topic) for pinned messages. selfName is for your own messages in
// a private chat, where Telegram doesn't say who sent them.
func searchTelegramPins(ctx context.Context, br *bridgev2.Bridge, portal *bridgev2.Portal, api *tg.Client, peer tg.InputPeerClass, topicID int, selfName string) ([]store.Pin, error) {
	if meta, ok := portal.Metadata.(*telegram.PortalMetadata); ok && meta.IsForumGeneral {
		topicID = 1
	}
	if topicID == ids.TopicIDSpaceRoom {
		return nil, nil // a forum's list of topics has no messages of its own
	}
	req := &tg.MessagesSearchRequest{Peer: peer, Filter: &tg.InputMessagesFilterPinned{}, Limit: maxTelegramPins}
	if topicID > 0 {
		req.TopMsgID = topicID
	}
	resp, err := api.MessagesSearch(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to search pinned messages: %w", err)
	}
	found, ok := resp.AsModified()
	if !ok {
		return nil, fmt.Errorf("unexpected search result %T", resp)
	}
	names := telegramNames(found.GetUsers(), found.GetChats())
	var pins []store.Pin
	for _, item := range found.GetMessages() {
		msg, ok := item.(*tg.Message)
		if !ok {
			continue
		}
		// Without a sender it's the chat speaking (a channel post), or one of the two people in a private chat.
		from, ok := msg.GetFromID()
		if !ok {
			from = msg.PeerID
		}
		sender := names[peerKey(from)]
		if _, private := msg.PeerID.(*tg.PeerUser); msg.Out && (sender == "" || private && !ok) {
			sender = selfName
		}
		// Looked up, never saved: a message stored here would be skipped when history is backfilled.
		messageID := ids.MakeMessageID(portal.PortalKey, msg.ID)
		bridged, err := br.DB.Message.GetFirstPartByID(ctx, portal.Receiver, messageID)
		if err != nil {
			return nil, err
		}
		pin := store.Pin{SenderName: sender, Body: telegramPinBody(msg), Timestamp: int64(msg.Date) * 1000}
		if bridged != nil {
			pin.EventID = bridged.MXID
		} else {
			// The ID it gets if history reaches it later.
			pin.EventID = br.Matrix.GenerateDeterministicEventID(portal.MXID, portal.PortalKey, messageID, "")
		}
		pins = append(pins, pin)
	}
	return pins, nil
}

func peerKey(peer tg.PeerClass) string {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return fmt.Sprintf("user:%d", p.UserID)
	case *tg.PeerChat:
		return fmt.Sprintf("chat:%d", p.ChatID)
	case *tg.PeerChannel:
		return fmt.Sprintf("channel:%d", p.ChannelID)
	}
	return ""
}

// telegramNames maps the people and chats that came with a result to their names.
func telegramNames(users []tg.UserClass, chats []tg.ChatClass) map[string]string {
	names := make(map[string]string)
	for _, item := range users {
		if user, ok := item.(*tg.User); ok {
			full := strings.TrimSpace(user.FirstName + " " + user.LastName)
			names[peerKey(&tg.PeerUser{UserID: user.ID})] = cmp.Or(full, user.Username, "Deleted account")
		}
	}
	for _, item := range chats {
		switch chat := item.(type) {
		case *tg.Chat:
			names[peerKey(&tg.PeerChat{ChatID: chat.ID})] = chat.Title
		case *tg.Channel:
			names[peerKey(&tg.PeerChannel{ChannelID: chat.ID})] = chat.Title
		}
	}
	return names
}

// telegramPinBody is the message's text or caption, or what kind of thing it is.
func telegramPinBody(msg *tg.Message) string {
	if msg.Message != "" {
		return msg.Message
	}
	switch msg.Media.(type) {
	case *tg.MessageMediaPhoto:
		return "Photo"
	case *tg.MessageMediaDocument:
		return "File"
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive, *tg.MessageMediaVenue:
		return "Location"
	case *tg.MessageMediaContact:
		return "Contact"
	case *tg.MessageMediaPoll:
		return "Poll"
	}
	return "Message"
}

// telegramAPIClient reads the connector's private Telegram client: it offers no way to ask for pins, and forking
// it for one field isn't worth it. A test fails if an update renames or retypes the field.
func telegramAPIClient(tc *telegram.TelegramClient) (*gotd.Client, error) {
	field := reflect.ValueOf(tc).Elem().FieldByName("client")
	if !field.IsValid() || field.Type() != reflect.TypeFor[*gotd.Client]() {
		return nil, errors.New("the Telegram connector no longer has the client field")
	}
	client := *(**gotd.Client)(unsafe.Pointer(field.UnsafeAddr()))
	if client == nil {
		return nil, errors.New("the Telegram client isn't set up")
	}
	return client, nil
}
