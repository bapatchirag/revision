package app

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/bapatchirag/revision/internal/selfupdate"
	"github.com/bapatchirag/revision/internal/svn"
)

// TestLongErrorToastStaysOnScreen guards the composed view against a raw svn
// error: the notice box must wrap inside the terminal rather than draw past its
// right edge, which the terminal would wrap and the border break.
func TestLongErrorToastStaysOnScreen(t *testing.T) {
	m := sizedModel(t)
	err := errors.New("svn: E155007: '/home/alice/work/wc/some/deeply/nested/path/to/a/file.go' is not a working copy; it is not under the root the command was run from")
	next, _ := m.Update(committedMsg{err: err})
	m = next.(*Model)

	view := m.View()
	if !strings.Contains(stripANSI(view), "E155007") {
		t.Fatalf("expected the failure toast, got:\n%s", stripANSI(view))
	}
	for i, ln := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(ln); w > m.width {
			t.Errorf("row %d width = %d, wider than the %d-column terminal:\n%s", i, w, m.width, stripANSI(ln))
		}
	}
}

func TestToastDismissedOnKey(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "a.go", State: svn.StateModified},
		{Path: "b.go", State: svn.StateModified},
	})
	next, _ := m.Update(committedMsg{revision: "9"})
	m = next.(*Model)
	if view := stripANSI(m.View()); !strings.Contains(view, "committed r9") {
		t.Fatalf("expected the commit toast, got:\n%s", view)
	}
	// Any interaction (here: navigating the Files panel) clears the toast.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	if view := stripANSI(m.View()); strings.Contains(view, "committed r9") {
		t.Errorf("the toast should clear on the next key, got:\n%s", view)
	}
}

func TestModalConfirmGolden(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "internal/app/app.go", State: svn.StateModified},
	})
	// The cursor opens on the app.go leaf (the tree skips the / root and the
	// internal/ and app/ directory rows), so delete targets the file directly.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(*Model)
	golden.RequireEqual(t, []byte(m.View()))
}

func TestHelpMenuOpensAndCloses(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "modified.go", State: svn.StateModified},
	})

	// "?" floats the keybindings menu over the layout.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(*Model)
	if !m.helping {
		t.Fatal("expected the help menu to open on ?")
	}
	view := stripANSI(m.View())
	for _, want := range []string{"Keybindings", "Stage / unstage", "space", "Quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("help view missing %q\n---\n%s", want, view)
		}
	}

	// While help is open, other keys are captured by the menu — q must not quit.
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}); cmd != nil {
		if _, ok := cmd().(tea.QuitMsg); ok {
			t.Error("q should not quit while the help menu is open")
		}
	}
	if !m.helping {
		t.Error("the help menu should stay open on a non-dismiss key")
	}

	// enter must NOT close the help menu — it is a read-only reference.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(*Model)
	if cmd != nil {
		next, _ = m.Update(cmd()) // deliver the resulting ActivatedMsg
		m = next.(*Model)
	}
	if !m.helping {
		t.Error("enter should not close the help menu")
	}

	// esc closes the help menu.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(*Model)
	if m.helping {
		t.Error("the help menu should close after esc")
	}
	if view := stripANSI(m.View()); strings.Contains(view, "Keybindings") {
		t.Error("the layout should return after closing help")
	}
}

func TestHelpMenuTogglesClosedWithQuestionMark(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(*Model)
	if !m.helping {
		t.Fatal("? should open the help menu")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(*Model)
	if m.helping {
		t.Error("? should toggle the help menu closed")
	}
}

func TestAuthFailureShowsHint(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "modified.go", State: svn.StateModified, Changelist: "revision:staged"},
	})
	authErr := errors.New("svn commit: E170001: No more credentials or we tried too many times.")
	next, _ := m.Update(committedMsg{err: authErr})
	m = next.(*Model)

	view := stripANSI(m.View())
	if !strings.Contains(view, "authentication required") {
		t.Errorf("expected an auth hint toast, got:\n%s", view)
	}
	if strings.Contains(view, "E170001") {
		t.Errorf("the raw svn error should be replaced by the hint, got:\n%s", view)
	}
}

func TestHelpMenuGolden(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "modified.go", State: svn.StateModified},
	})
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(*Model)
	golden.RequireEqual(t, []byte(m.View()))
}

// availableRelease is the fixture release the update-prompt tests offer.
var availableRelease = selfupdate.Release{Tag: "v1.5.0", Version: "1.5.0", URL: "https://example.test/r"}

// releaseAPIReply supplies the GitHub response without a network request.
type releaseAPIReply string

func (reply releaseAPIReply) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(reply)))}, nil
}

func TestManualUpdateCheckBypassesStartupCache(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	m := loadItems(t, sizedModel(t), nil)
	m.build = selfupdate.Build{Version: "1.4.0", Channel: "release"}
	http.DefaultTransport = releaseAPIReply(`{"tag_name":"v1.4.1"}`)
	startup := msgOf[updateAvailableMsg](t, checkUpdateCmd(m.build))

	http.DefaultTransport = releaseAPIReply(`{"tag_name":"v1.5.0"}`)
	_, cmd := m.Update(keyRunes("V"))
	if cmd == nil {
		t.Fatal("V did not start a check")
	}
	if _, again := m.Update(keyRunes("V")); again != nil {
		t.Fatal("V started a second check while the first was running")
	}
	m.Update(cmd())
	if !strings.Contains(stripANSI(m.View()), "Update available: v1.5.0") {
		t.Fatal("manual check did not offer the fresh release")
	}
	m = stepKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(startup)
	if m.updating {
		t.Error("a late startup reply reopened the dismissed update prompt")
	}
}

func TestManualUpdateCheckReportsOutcome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	m := loadItems(t, sizedModel(t), nil)
	if _, cmd := m.Update(keyRunes("V")); cmd != nil || !strings.Contains(m.toast.Message(), "Only release builds") {
		t.Fatal("development builds should explain why V cannot check for updates")
	}
	m.build = selfupdate.Build{Version: "1.5.0", Channel: "release"}
	for _, tt := range []struct{ reply, want string }{
		{`{"tag_name":"v1.5.0"}`, "revision 1.5.0 is up to date"},
		{`{}`, "Update check failed: github: latest release has no tag"},
	} {
		http.DefaultTransport = releaseAPIReply(tt.reply)
		m = stepKey(t, m, keyRunes("V"))
		if !m.showingToast || m.toast.Message() != tt.want || m.updating {
			t.Errorf("V: got notice %q, want %q and no install prompt", m.toast.Message(), tt.want)
		}
	}
}

func TestUpdatePromptOpensOnAvailable(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	if !m.updating {
		t.Fatal("expected the update prompt to open when a newer release is available")
	}
	view := stripANSI(m.View())
	for _, want := range []string{"Update available: v1.5.0", "Update with cURL", "Update with Go", "Don't update this time"} {
		if !strings.Contains(view, want) {
			t.Errorf("update prompt missing %q\n---\n%s", want, view)
		}
	}
}

func TestUpdatePromptCurlQuitsWithPendingMethod(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	// enter on the first item (Update with cURL) emits an ActivatedMsg…
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(*Model)
	if cmd == nil {
		t.Fatal("expected a command from selecting a menu item")
	}
	// …which, once delivered, records the method and quits.
	next, cmd = m.Update(cmd())
	m = next.(*Model)
	if cmd == nil {
		t.Fatal("expected a quit command after choosing an update method")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}
	method, rel, chosen := m.PendingUpdate()
	if !chosen || method != selfupdate.MethodCurl {
		t.Errorf("PendingUpdate() = (%v, %v), want (curl, true)", method, chosen)
	}
	if rel != availableRelease {
		t.Errorf("PendingUpdate() release = %+v, want %+v", rel, availableRelease)
	}
}

func TestUpdatePromptGoQuitsWithPendingMethod(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	// Move to the second item (Update with Go), then select it.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(*Model)
	next, _ = m.Update(cmd())
	m = next.(*Model)

	method, rel, chosen := m.PendingUpdate()
	if !chosen || method != selfupdate.MethodGo {
		t.Errorf("PendingUpdate() = (%v, %v), want (go, true)", method, chosen)
	}
	if rel != availableRelease {
		t.Errorf("PendingUpdate() release = %+v, want %+v", rel, availableRelease)
	}
}

func TestUpdatePromptDeclineDismissesWithoutUpdate(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	// Third item is "Don't update this time": it closes the prompt and records
	// no pending update.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(*Model)
	if cmd != nil {
		next, _ = m.Update(cmd())
		m = next.(*Model)
	}
	if m.updating {
		t.Error("the prompt should close after declining")
	}
	if _, _, chosen := m.PendingUpdate(); chosen {
		t.Error("declining must not record a pending update")
	}
}

func TestUpdatePromptEscDismisses(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(*Model)
	if cmd != nil {
		next, _ = m.Update(cmd()) // deliver the DismissMsg
		m = next.(*Model)
	}
	if m.updating {
		t.Error("esc should dismiss the update prompt")
	}
	if _, _, chosen := m.PendingUpdate(); chosen {
		t.Error("dismissing must not record a pending update")
	}
	if view := stripANSI(m.View()); strings.Contains(view, "Update available") {
		t.Error("the layout should return after dismissing the update prompt")
	}
}

func TestUpdatePromptIsHeldUntilTheOverlayCloses(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "modified.go", State: svn.StateModified, Changelist: "revision:staged"},
	})
	// Open the commit editor, then let the update check land underneath it.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(*Model)
	if !m.editing {
		t.Fatal("expected the commit editor to be open")
	}
	next, _ = m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)
	if m.updating {
		t.Error("the update prompt must not steal focus from an active overlay")
	}
	if m.deferredUpdate == nil {
		t.Fatal("the release must be held rather than dropped")
	}

	// Dismissing the editor frees the screen, and the prompt takes its turn.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(*Model)
	if cmd != nil {
		next, _ = m.Update(cmd())
		m = next.(*Model)
	}
	if !m.updating {
		t.Fatal("the held update should be offered once the screen is free")
	}
	if m.updateRel != availableRelease {
		t.Errorf("offered %+v, want %+v", m.updateRel, availableRelease)
	}
	if m.deferredUpdate != nil {
		t.Error("an offered release must not stay queued")
	}
}

func TestUpdatePromptIsHeldUntilTheWorkingCopyLoads(t *testing.T) {
	// The check is batched with the initial load, so it can land first.
	m := sizedModel(t)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)
	if m.updating {
		t.Error("the update prompt must not land before the working copy does")
	}

	m = loadItems(t, m, []svn.StatusItem{{Path: "modified.go", State: svn.StateModified}})
	if !m.updating {
		t.Fatal("the held update should be offered once the status arrives")
	}
}

func TestUpdatePromptTakesPriorityOverSSHUnlock(t *testing.T) {
	update := updateAvailableMsg{rel: availableRelease}
	for _, tt := range []struct {
		name   string
		first  tea.Msg
		second tea.Msg
		input  string
	}{
		{"update first", update, sshCheckedMsg{}, ""},
		{"SSH first", sshCheckedMsg{}, update, "partial"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := sshModel(t)
			m.Update(tt.first)
			if tt.input != "" {
				m = stepKey(t, m, keyRunes(tt.input))
			} else if !m.updating {
				t.Fatal("the update prompt should not wait for the SSH check")
			}
			m.Update(tt.second)
			view := stripANSI(m.View())
			if !strings.Contains(view, "Update available: "+availableRelease.Tag) || strings.Contains(view, "SSH key passphrase") {
				t.Fatalf("only the update prompt should be visible:\n%s", view)
			}

			m = stepKey(t, m, keyRunes("x"))
			m = stepKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			view = stripANSI(m.View())
			if !strings.Contains(view, "SSH key passphrase") || strings.Contains(view, "Update available") {
				t.Fatalf("dismissing the update should reveal the passphrase prompt:\n%s", view)
			}
			m = stepKey(t, m, keyRunes("y"))
			if m.passEditor.Value() != tt.input+"y" {
				t.Error("passphrase input was lost or received a key meant for the update menu")
			}
		})
	}
}

func TestUpdatePromptIsNotReofferedAfterBeingDeclined(t *testing.T) {
	m := loadItems(t, sizedModel(t), nil)
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(*Model)
	if cmd != nil {
		next, _ = m.Update(cmd())
		m = next.(*Model)
	}
	// A few more messages: a dismissal is final for the session.
	next, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(*Model)
	if m.updating {
		t.Error("a dismissed update must not come back")
	}
}

func TestUpdatePromptGolden(t *testing.T) {
	m := loadItems(t, sizedModel(t), []svn.StatusItem{
		{Path: "modified.go", State: svn.StateModified},
	})
	next, _ := m.Update(updateAvailableMsg{rel: availableRelease})
	m = next.(*Model)
	golden.RequireEqual(t, []byte(m.View()))
}
