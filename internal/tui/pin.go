package tui

import (
	"slices"

	backendconfig "github.com/whyyor/tuimessenger/internal/config"
)

// pinIcon marks a pinned chat in the chat list (nf-md-pin).
const pinIcon = "\U000f0403"

// togglePin pins the open chat at the top of the chat list, or unpins it: tuimessenger.yaml's top-level pinned, kept
// on this computer only (WhatsApp and Telegram pins aren't touched). A pinned chat leads every list it's in: All, and
// the profiles that list it.
func (view *MainView) togglePin() {
	if view.currentRoom == nil {
		toasts.Show(toastInfo, "Open a chat first")
		return
	}
	roomID, name := view.openChat()
	pinned := slices.Clone(view.config.Pinned)
	if i := slices.Index(pinned, roomID); i >= 0 {
		pinned = slices.Delete(pinned, i, i+1)
	} else {
		pinned = append(pinned, roomID)
	}
	path, key := profileFile(), []string{"pinned"}
	var err error
	if len(pinned) > 0 {
		err = backendconfig.SetStringsAt(path, key, pinned)
	} else {
		err = backendconfig.DeleteKey(path, key)
	}
	if err != nil {
		toasts.Show(toastError, "Couldn't save the pin: "+err.Error())
		return
	}
	view.config.Pinned = pinned
	if slices.Contains(pinned, roomID) {
		toasts.Show(toastSuccess, "Pinned "+name)
	} else {
		toasts.Show(toastSuccess, "Unpinned "+name)
	}
}
