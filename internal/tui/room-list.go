// gomuks - A terminal Matrix client written in Go.
// Copyright (C) 2020 Tulir Asokan
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package tui

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
	"go.mau.fi/mauview"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/hicli/database"
	"github.com/whyyor/tuimessenger/internal/rpc/store"
	"github.com/whyyor/tuimessenger/internal/tui/widget"
)

type RoomList struct {
	lock sync.RWMutex

	parent *MainView

	rooms    []*store.RoomListEntry
	selected id.RoomID

	// muted is parsed from pushRules, and reparsed only when sync replaces it.
	// mutedLock guards both; it never takes lock, so it's safe under it.
	mutedLock sync.Mutex
	pushRules *database.AccountData
	muted     map[id.RoomID]bool

	scrollOffset int
	height       int
	width        int

	// The profile bar's pills and footer as last drawn, so clicks land on what's on screen.
	pills  []profilePill
	footer bool

	// The item main text color.
	mainTextColor tcell.Color
	// The text color for selected items.
	selectedTextColor tcell.Color
	// The background color for selected items.
	selectedBackgroundColor tcell.Color
}

func NewRoomList(parent *MainView) *RoomList {
	list := &RoomList{
		parent: parent,

		scrollOffset: 0,

		mainTextColor:           tcell.ColorDefault,
		selectedTextColor:       ColorSelectionText,
		selectedBackgroundColor: ColorSelectionBackground,
	}
	return list
}

func (list *RoomList) SetSelected(roomID id.RoomID) {
	list.selected = roomID
	pos := list.index(roomID)
	if pos <= list.scrollOffset {
		list.scrollOffset = pos - 1
	} else if pos >= list.scrollOffset+list.height {
		list.scrollOffset = pos - list.height + 1
	}
	if list.scrollOffset < 0 {
		list.scrollOffset = 0
	}
}

func (list *RoomList) HasSelected() bool {
	return list.selected != ""
}

func (list *RoomList) SelectedRoom() id.RoomID {
	return list.selected
}

func (list *RoomList) Previous() id.RoomID {
	list.lock.RLock()
	defer list.lock.RUnlock()
	idx := list.index(list.selected)
	if idx > 0 && idx < len(list.rooms) {
		return list.rooms[idx-1].RoomID
	}
	return ""
}

func (list *RoomList) Next() id.RoomID {
	list.lock.RLock()
	defer list.lock.RUnlock()
	if len(list.rooms) == 0 {
		return ""
	}
	if list.selected == "" {
		return list.rooms[0].RoomID
	}
	idx := list.index(list.selected)
	if idx >= 0 && idx < len(list.rooms)-1 {
		return list.rooms[idx+1].RoomID
	}
	return ""
}

// BrowseStep returns the room the browse cursor moves to: the newest room
// when nothing is highlighted yet, otherwise one row down or up. It stays
// put at either end.
func (list *RoomList) BrowseStep(down bool) id.RoomID {
	// rooms is otherwise only filled by Draw, which never runs while the
	// sidebar is hidden.
	if list.parent != nil {
		list.lock.Lock()
		list.rooms = list.visibleRooms(list.selected)
		list.lock.Unlock()
	}
	var next id.RoomID
	if !list.HasSelected() {
		next = list.Next()
	} else if down {
		next = list.Next()
	} else {
		next = list.Previous()
	}
	if next == "" {
		return list.selected
	}
	return next
}

func (list *RoomList) NextWithActivity() id.RoomID {
	list.lock.RLock()
	defer list.lock.RUnlock()
	for _, room := range list.rooms {
		if room.UnreadHighlights > 0 || room.UnreadMessages > 0 || room.MarkedUnread {
			return room.RoomID
		}
	}
	return ""
}

func (list *RoomList) index(roomID id.RoomID) int {
	return slices.IndexFunc(list.rooms, func(entry *store.RoomListEntry) bool {
		return entry.RoomID == roomID
	})
}

func (list *RoomList) OnKeyEvent(_ mauview.KeyEvent) bool {
	return false
}

func (list *RoomList) OnPasteEvent(_ mauview.PasteEvent) bool {
	return false
}

func (list *RoomList) OnMouseEvent(event mauview.MouseEvent) bool {
	if event.HasMotion() {
		return false
	}
	switch event.Buttons() {
	case tcell.WheelUp:
		list.addScrollOffset(-WheelScrollOffsetDiff)
		return true
	case tcell.WheelDown:
		list.addScrollOffset(WheelScrollOffsetDiff)
		return true
	case tcell.Button1:
		_, y := event.Position()
		if y < list.headerRows() {
			list.lock.RLock()
			pills := list.pills
			list.lock.RUnlock()
			if x, _ := event.Position(); len(pills) > 0 && y == list.headerRows()-1 {
				if pill, ok := pillAt(pills, x); ok {
					list.parent.switchProfile(pill.id, pill.title)
					return true
				}
				return false
			}
			if list.profileShown() {
				list.parent.ShowModal(NewProfileSwitcher(list.parent)) // the profile's name: switch it
				return true
			}
			return false
		}
		if roomID, ok := list.roomAt(y); ok {
			list.parent.SwitchRoom(roomID)
			return true
		}
	}
	return false
}

func (list *RoomList) addScrollOffset(offset int) {
	list.scrollOffset += offset
	if list.scrollOffset > len(list.rooms)-list.height {
		list.scrollOffset = len(list.rooms) - list.height
	}
	if list.scrollOffset < 0 {
		list.scrollOffset = 0
	}
}

// panels reports whether the list is drawn as a panel, with a title row.
func (list *RoomList) panels() bool {
	return list.parent != nil && list.parent.config != nil && list.parent.config.Preferences.EnablePanels
}

func (list *RoomList) Focus() {}
func (list *RoomList) Blur()  {}

// mutedSet returns the muted chats, reparsing push rules only when sync
// replaced them. The map is replaced, never mutated, so callers may keep it.
func (list *RoomList) mutedSet() map[id.RoomID]bool {
	list.mutedLock.Lock()
	defer list.mutedLock.Unlock()
	if ad := list.parent.matrix.Store.GetAccountData(event.AccountDataPushRules); ad != list.pushRules {
		list.pushRules = ad
		list.muted = nil
		if ad != nil {
			list.muted = mutedRooms(ad.Content)
		}
	}
	return list.muted
}

func (list *RoomList) IsMuted(roomID id.RoomID) bool {
	return list.mutedSet()[roomID]
}

// hiddenNetworks is the rule for leaving a network's chats out of the lists: logged-out networks (unless
// show_logged_out is on) and networks outside the active profile. Never nil, so callers can call it directly.
func (list *RoomList) hiddenNetworks() func(bridge string) bool {
	return list.hiddenNetworksFor(true)
}

// hiddenNetworksFor is hiddenNetworks, without the profile when withProfile is false (Ctrl+k's "all chats").
func (list *RoomList) hiddenNetworksFor(withProfile bool) func(bridge string) bool {
	loggedOut := networkLoggedOut
	if list.parent.config.Preferences.ShowLoggedOut {
		loggedOut = func(string) bool { return false }
	}
	// Worked out once here; the returned function runs for every chat in the list.
	networks, all := list.parent.config.ProfileNetworks()
	all = all || !withProfile
	active := list.parent.config.Preferences.Profile
	if name, ok := strings.CutPrefix(active, "network:"); ok && loggedOut(name) {
		all = true
	}
	return func(bridge string) bool {
		switch {
		case loggedOut(bridge):
			return true
		case all:
			return false
		case bridge == "":
			return true // notes to self and bridge bots: only in "all"
		default:
			return !slices.Contains(networks, bridge)
		}
	}
}

// hiddenRooms is the rule for leaving a chat out of the lists: hiddenNetworks, except that the active profile's
// single chats (profiles.<name>.chats) are shown whatever their network, unless that network is logged out.
func (list *RoomList) hiddenRooms() func(room *store.RoomListEntry) bool {
	return list.hiddenRoomsFor(true)
}

// hiddenRoomsFor is hiddenRooms, without the profile when withProfile is false (Ctrl+k's "all chats").
func (list *RoomList) hiddenRoomsFor(withProfile bool) func(room *store.RoomListEntry) bool {
	byNetwork := list.hiddenNetworksFor(withProfile)
	var chats []string
	if withProfile {
		chats = list.parent.config.ProfileChats()
	}
	if len(chats) == 0 {
		return func(room *store.RoomListEntry) bool { return byNetwork(room.Bridge) }
	}
	loggedOut := networkLoggedOut
	if list.parent.config.Preferences.ShowLoggedOut {
		loggedOut = func(string) bool { return false }
	}
	return func(room *store.RoomListEntry) bool {
		if slices.Contains(chats, string(room.RoomID)) {
			return loggedOut(room.Bridge)
		}
		return byNetwork(room.Bridge)
	}
}

// visibleRooms is what the chat list shows: listedRooms with the local seen state, pinned chats first (in the order
// they were pinned), then the rest newest first. open stays listed. Call without list.lock held by a writer.
func (list *RoomList) visibleRooms(open id.RoomID) []*store.RoomListEntry {
	rooms := applyLocalSeen(list.parent.matrix, listedRooms(list.parent.matrix.ReversedRoomList.Current(), open, list.hiddenRooms()))
	return pinnedFirst(rooms, list.parent.config.Pinned)
}

// pinnedFirst moves the pinned chats to the top, in pinned's order; the others keep theirs. A new slice.
func pinnedFirst(rooms []*store.RoomListEntry, pinned []string) []*store.RoomListEntry {
	if len(pinned) == 0 {
		return rooms
	}
	out := make([]*store.RoomListEntry, 0, len(rooms))
	for _, roomID := range pinned {
		if i := slices.IndexFunc(rooms, func(r *store.RoomListEntry) bool { return string(r.RoomID) == roomID }); i >= 0 {
			out = append(out, rooms[i])
		}
	}
	for _, room := range rooms {
		if !slices.Contains(pinned, string(room.RoomID)) {
			out = append(out, room)
		}
	}
	return out
}

// UnreadRooms is the hint screen's list: see unreadRooms.
func (list *RoomList) UnreadRooms() []*store.RoomListEntry {
	muted := list.mutedSet()
	return unreadRooms(applyLocalSeen(list.parent.matrix, listedRooms(list.parent.matrix.ReversedRoomList.Current(), "", list.hiddenRooms())), muted)
}

// unreadRooms keeps chats with unread messages (or marked unread) that
// aren't muted, newest first as given.
func unreadRooms(rooms []*store.RoomListEntry, muted map[id.RoomID]bool) []*store.RoomListEntry {
	var out []*store.RoomListEntry
	for _, room := range rooms {
		unread := room.UnreadMessages > 0 || room.UnreadNotifications > 0 || room.UnreadHighlights > 0 || room.MarkedUnread
		if unread && !muted[room.RoomID] {
			out = append(out, room)
		}
	}
	return out
}

func (list *RoomList) Draw(screen mauview.Screen) {
	profile := ""
	if list.profileShown() {
		profile = activeProfileTitle(list.parent)
		if p := list.parent.config.FindProfile(list.parent.config.Preferences.Profile); p != nil && p.MuteOthers {
			profile += " " + mutedIcon // only its networks notify: say so, so missing notifications aren't a mystery
		}
	}
	barWidth, _ := screen.Size()
	if list.panels() {
		barWidth--
	}
	pills := list.profileBar(barWidth - 1)
	list.lock.Lock()
	list.pills = pills
	list.lock.Unlock()
	if list.panels() {
		// A panel with its title on the first row; its right column is left
		// to the screen as the gap before the chat.
		w, h := screen.Size()
		paintBackground(screen, 0, 0, w-1, h, ColorPane)
		title := "Chats"
		if profile != "" {
			title += " · " + profile
		}
		drawPanelTitle(screen, 1, 0, w-2, title, ColorStatusText)
		screen = &mauview.ProxyScreen{Parent: screen, OffsetY: 1, Width: max(w-1, 0), Height: max(h-1, 0)}
		if len(pills) > 0 {
			w, h = screen.Size()
			list.drawProfileBar(screen, pills, 0, w)
			screen = &mauview.ProxyScreen{Parent: screen, OffsetY: 1, Width: w, Height: max(h-1, 0)}
		}
	} else if len(pills) > 0 {
		// All and your profiles as pills, the active one highlighted; a click switches.
		w, h := screen.Size()
		list.drawProfileBar(screen, pills, 0, w)
		screen = &mauview.ProxyScreen{Parent: screen, OffsetY: 1, Width: w, Height: max(h-1, 0)}
	} else if profile != "" {
		// The active profile on its own row, so a filtered list never looks like missing chats.
		w, h := screen.Size()
		widget.WriteLine(screen, mauview.AlignLeft, profileIcon+" "+profile, 1, 0, max(w-1, 0),
			tcell.StyleDefault.Foreground(ColorStatusText))
		screen = &mauview.ProxyScreen{Parent: screen, OffsetY: 1, Width: w, Height: max(h-1, 0)}
	}
	list.lock.Lock()
	list.rooms = list.visibleRooms(list.selected)
	list.width, list.height = screen.Size()
	footer := list.profileFooter(len(list.rooms))
	list.footer = footer != "" && list.height > 2
	if list.footer {
		list.height--
		widget.WriteLine(screen, mauview.AlignLeft, footer, 1, list.height, max(list.width-1, 0),
			tcell.StyleDefault.Foreground(ColorStatusText))
	}
	roomSlice := list.rooms[min(len(list.rooms), list.scrollOffset):min(len(list.rooms), list.scrollOffset+list.height)]
	muted := list.mutedSet()
	list.lock.Unlock()

	for y, room := range roomSlice {
		unread := room.MarkedUnread || room.UnreadNotifications > 0 || room.UnreadHighlights > 0
		isSelected := room.RoomID == list.selected
		loggedOut := networkLoggedOut(room.Bridge) // shown only by show_logged_out, or while open
		rowStyle := tcell.StyleDefault.
			Foreground(list.mainTextColor).
			Bold(unread)
		if loggedOut {
			rowStyle = rowStyle.Foreground(ColorStatusText)
		}
		if isSelected {
			rowStyle = rowStyle.
				Foreground(list.selectedTextColor).
				Background(list.selectedBackgroundColor)
		}
		// Paint the full row first so selection and badges share one background.
		widget.WriteLinePadded(screen, mauview.AlignLeft, "", 0, y, list.width, rowStyle)

		icon, iconColor := BridgeIconColor(room.Bridge)
		iconStyle := rowStyle.Foreground(iconColor)
		if isSelected || loggedOut {
			// Brand colors clash on the red selection bar, and a logged-out network's icon is dim like its name.
			iconStyle = rowStyle
		}
		// Icons never bold (unread rows are): Nerd Font glyphs have no bold face.
		widget.WriteLine(screen, mauview.AlignLeft, icon, 1, y, 2, iconStyle.Bold(false))

		// Reserve space on the right for the unread badge before truncating.
		badge := ""
		badgeStyle := rowStyle
		if room.UnreadMessages > 0 {
			badge = "99+"
			if room.UnreadMessages < 100 {
				badge = strconv.Itoa(room.UnreadMessages)
			}
			badgeStyle = rowStyle.Bold(true)
			if !isSelected {
				badgeColor := ColorUnreadBadge
				if room.UnreadHighlights > 0 {
					badgeColor = ColorUnreadHighlight
				}
				badgeStyle = badgeStyle.Foreground(badgeColor)
			}
		} else if room.MarkedUnread {
			badge = "●"
			if !isSelected {
				badgeStyle = rowStyle.Foreground(ColorUnreadBadge)
			}
		}
		if !isSelected && drafts.has(room.RoomID) {
			// Something waits in this chat's message box.
			if badge == "" {
				badge, badgeStyle = draftIcon, rowStyle.Foreground(ColorStatusText)
			} else {
				badge = draftIcon + " " + badge
			}
		}
		if slices.Contains(list.parent.config.Pinned, string(room.RoomID)) {
			if badge != "" {
				badge = pinIcon + " " + badge
			} else {
				badge, badgeStyle = pinIcon, rowStyle.Foreground(ColorStatusText)
			}
		}
		if muted[room.RoomID] {
			// Muted: grey count, then the bell; never red.
			if badge != "" {
				badge += " "
			}
			badge += "\U000f009b" // nf-md-bell_off
			if !isSelected {
				badgeStyle = rowStyle.Foreground(tcell.ColorGray)
			}
		}

		nameMax := list.width - 3 - 1
		if badge != "" {
			badgeWidth := runewidth.StringWidth(badge)
			nameMax -= badgeWidth + 1
			widget.WriteLine(screen, mauview.AlignLeft, badge, list.width-badgeWidth-1, y, badgeWidth, badgeStyle)
		}
		writeNameAlias(screen, 3, y, nameMax, room.Name, list.parent.showAlias(room.RoomID), rowStyle, aliasDim(rowStyle))
	}
}

// profileShown says whether a profile other than All is active, so the list names it.
func (list *RoomList) profileShown() bool {
	return activeProfileTitle(list.parent) != "All"
}

// headerRows are the rows above the chats: the panels title (which then names the profile too), or the profile's
// own row. Draw and OnMouseEvent both use it, so a click always lands on the chat drawn there.
func (list *RoomList) headerRows() int {
	list.lock.RLock()
	bar := len(list.pills) > 0
	list.lock.RUnlock()
	switch {
	case list.panels() && bar:
		return 2
	case list.panels() || bar || list.profileShown():
		return 1
	}
	return 0
}

// roomAt is the chat drawn on screen row y of the list (header rows included in y).
func (list *RoomList) roomAt(y int) (id.RoomID, bool) {
	y -= list.headerRows()
	list.lock.RLock()
	defer list.lock.RUnlock()
	if y >= list.height { // the footer
		return "", false
	}
	y += list.scrollOffset
	if y < list.scrollOffset || y >= len(list.rooms) {
		return "", false
	}
	return list.rooms[y].RoomID, true
}
