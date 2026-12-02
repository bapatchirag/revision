package app

import (
	"errors"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/bapatchirag/revision/internal/sshagent"
	"github.com/bapatchirag/revision/internal/tui/component"
)

// systemEvent handles the messages about the process rather than the working
// copy: the terminal resizing, a load failing outright, the background watcher
// and update check, and the SSH handshake the first load waits on. It reports
// whether it owned the message.
func (m *Model) systemEvent(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		if m.focus.Index() == panelShelf && m.panelRects()[panelShelf].h == 0 {
			return m.afterFocusChange(), true
		}
		if m.editing {
			m.sizeEditor()
		}
		if m.naming {
			m.sizeNameEditor()
		}
		if m.savingDiff {
			m.sizeDiffEditor()
		}
		if m.shelfNaming {
			m.sizeShelfName()
		}
		if m.shelfRenaming {
			m.sizeShelfRename()
		}
		if m.retargeting {
			m.sizeSourcePath()
		}
		if m.switchingRepo {
			m.sizeRepoSwitch()
		}
		if m.splitting {
			m.sizeSplitDiff()
		}
		if m.merging {
			m.sizeMerge()
		}
		if m.confirming {
			m.sizeModal()
		}
		if m.helping {
			m.sizeMenu()
		}
		if m.updating {
			m.sizeUpdateMenu()
		}
		if m.configuring {
			m.sizeForm()
		}
		if m.unlocking {
			m.sizeUnlock()
		}
		if m.updatingWC {
			m.sizeProgress()
		}
		return nil, true

	case errMsg:
		m.loading = false
		m.err = msg.err
		m.refreshChrome()
		return nil, true

	case workingCopyChangedMsg:
		return m.observeWorkingCopy(msg), true

	case updateAvailableMsg:
		// A late startup reply must not replace or re-offer a manual result.
		if !m.ignoreStartupUpdate {
			m.offerUpdate(msg.rel)
		}
		return nil, true

	case manualUpdateCheckedMsg:
		m.checkingForUpdate = false
		if m.aborting {
			return nil, true // keep the fatal SSH notice on screen
		}
		if msg.err != nil {
			m.showToast("Update check failed: "+msg.err.Error(), component.LevelError)
			return nil, true
		}
		m.ignoreStartupUpdate = true
		m.deferredUpdate = nil
		if msg.newer {
			if m.toast.Message() == checkingForUpdateNotice {
				m.dismissToast()
			}
			m.offerUpdate(msg.rel)
		} else {
			m.showToast("revision "+m.build.Version+" is up to date", component.LevelSuccess)
		}
		return nil, true

	case startupNoticeMsg:
		// A one-time notice surfaced at launch (e.g. config values reset during
		// reconciliation). It behaves like any toast: it clears on the next key.
		m.showToast(msg.text, component.LevelWarning)
		return nil, true

	case sshCheckedMsg:
		switch {
		case msg.err != nil:
			// The agent is unreachable or ssh-add is missing: there is nothing to
			// unlock and the key is required, so surface the error and quit.
			return m.abort("ssh-agent unavailable: " + msg.err.Error()), true
		case msg.loaded:
			m.needsSSHKey = false
			return m.beginInitialLoad(), true
		default:
			m.openUnlock()
			return nil, true
		}

	case sshAddedMsg:
		if !m.unlocking {
			return nil, true
		}
		m.adding = false
		if msg.err != nil {
			if errors.Is(msg.err, sshagent.ErrAgentUnreachable) {
				return m.abort("ssh-agent unavailable: " + msg.err.Error()), true
			}
			m.passAttempts++
			if m.passAttempts >= maxPassphraseAttempts {
				return m.abort(fmt.Sprintf("SSH key not added after %d attempts; it is required for this working copy", m.passAttempts)), true
			}
			m.showToast(fmt.Sprintf("wrong passphrase (%d/%d) — try again", m.passAttempts, maxPassphraseAttempts), component.LevelError)
			m.passEditor.Reset()
			m.passEditor.Focus()
			return nil, true
		}
		m.showToast("SSH key added", component.LevelSuccess)
		m.closeUnlock()
		m.needsSSHKey = false
		return m.beginInitialLoad(), true

	case sourceChangedMsg:
		return m.applySourceChange(msg), true

	case reposFoundMsg:
		return m.applyRepos(msg), true
	}
	return nil, false
}
