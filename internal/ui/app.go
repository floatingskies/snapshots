package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type clearStatusMsg struct{ seq int }

// App is the root Bubble Tea model.
type App struct {
	th   Theme
	w    int
	h    int
	sp   spinner.Model
	snap snapshotsView

	modal     *modal
	status    string
	statusErr bool
	statusSeq int
}

// New builds the application model.
func New() *App {
	a := &App{th: NewTheme(), w: 100, h: 30}
	a.sp = spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(a.th.Accent))
	a.snap = newSnapshotsView(a)
	return a
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(a.sp.Tick, a.snap.Init())
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return a, nil
	case tea.KeyMsg:
		return a, a.handleKey(msg)
	case spinner.TickMsg:
		var cmd tea.Cmd
		a.sp, cmd = a.sp.Update(msg)
		return a, cmd
	}
	return a, a.route(msg)
}

func (a *App) route(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case clearStatusMsg:
		if msg.seq == a.statusSeq {
			a.status = ""
			a.statusErr = false
		}
		return nil
	case snapshotsLoadedMsg, snapshotsCaptureMsg, snapshotActionDoneMsg:
		return a.snap.handleMsg(msg)
	}
	if a.modal != nil {
		cmd, _ := a.modal.update(msg)
		return cmd
	}
	return nil
}

func (a *App) handleKey(key tea.KeyMsg) tea.Cmd {
	if key.String() == "ctrl+c" {
		return tea.Quit
	}
	if a.modal != nil {
		cmd, done := a.modal.update(key)
		if done {
			a.modal = nil
		}
		return cmd
	}
	if a.snap.filter.on {
		return a.snap.key(key)
	}
	switch key.String() {
	case "q":
		return tea.Quit
	case "?":
		return a.openModal(newInfo("Keys", globalHelp))
	}
	return a.snap.key(key)
}

// setStatus shows a transient message in the status bar.
func (a *App) setStatus(text string, isErr bool) tea.Cmd {
	a.status = text
	a.statusErr = isErr
	a.statusSeq++
	seq := a.statusSeq
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{seq: seq}
	})
}

// keyHints renders "key action · key action" pairs.
func (a *App) keyHints(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, a.th.Key.Render(pairs[i])+" "+a.th.Muted.Render(pairs[i+1]))
	}
	return strings.Join(parts, a.th.Muted.Render(" · "))
}

func (a *App) View() string {
	w, h := a.w, a.h
	if w < 40 {
		w = 40
	}
	if h < 12 {
		h = 12
	}
	contentH := h - 3
	content := fitBlock(a.snap.View(w, contentH), w, contentH)
	if a.modal != nil {
		content = a.modalView(w, contentH)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		a.header(w),
		content,
		a.statusBar(w),
		a.helpBar(w),
	)
}

func (a *App) header(w int) string {
	left := a.th.Accent.Render(" arch-ops ") + a.th.Muted.Render("│") + a.th.Text.Render(" snapshots ")
	right := a.th.Muted.Render("? help ")
	if a.snap.loading {
		right = a.sp.View() + " "
	}
	if lipgloss.Width(left)+lipgloss.Width(right)+2 > w {
		right = ""
	}
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
	return fit(left+strings.Repeat(" ", gap)+right, w)
}

func (a *App) statusBar(w int) string {
	if a.status == "" {
		return fit("", w)
	}
	style := a.th.Success
	if a.statusErr {
		style = a.th.Danger
	}
	return fit(" "+style.Render("• "+a.status), w)
}

func (a *App) helpBar(w int) string {
	help := a.keyHints("n", "new", "d", "delete", "i", "rollback", "R", "reload", "/", "filter", "q", "quit")
	return fit(" "+help, w)
}

const globalHelp = `arch-ops snapshots — keys

 n                 create a snapshot (asks for a description)
 d                 delete the selected snapshot
 i                 show safe rollback instructions
 j / k, arrows     move the selection
 g / G             first / last snapshot
 /                 filter by type, date or description
 R                 reload; asks for root when needed
 y / n             accept / cancel a confirmation
 q / ctrl+c        quit

snapper and timeshift both need root. arch-ops asks for the
password through pkexec or sudo, then returns to the list.`
