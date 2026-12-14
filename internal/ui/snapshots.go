package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/floatingskies/arch-ops-snapshots/internal/sys"
)

type snapshotsLoadedMsg struct {
	src      sys.SnapshotSource
	snaps    []sys.Snapshot
	err      error
	needRoot bool
	seq      int
}

type snapshotsCaptureMsg struct {
	path string
	err  error
}

type snapshotActionDoneMsg struct {
	action string
	err    error
}

type snapshotsView struct {
	app *App

	src      sys.SnapshotSource
	all      []sys.Snapshot
	filtered []sys.Snapshot
	table    table.Model
	filter   filter

	loading  bool
	needRoot bool
	err      string
	loadSeq  int
	colWidth int
}

func newSnapshotsView(a *App) snapshotsView {
	t := table.New(table.WithStyles(a.th.TableStyles()), table.WithFocused(true))
	return snapshotsView{
		app:    a,
		table:  t,
		filter: newFilter("type, date, description"),
	}
}

func (t *snapshotsView) Init() tea.Cmd {
	return t.load()
}

func (t *snapshotsView) load() tea.Cmd {
	t.loading = true
	t.loadSeq++
	seq := t.loadSeq
	return func() tea.Msg {
		src := sys.DetectSnapshots()
		if src.Tool == "" {
			return snapshotsLoadedMsg{src: src, seq: seq,
				err: errors.New("neither snapper nor timeshift is installed")}
		}
		snaps, err := sys.ListSnapshots(src)
		needRoot := errors.Is(err, sys.ErrSnapshotRoot)
		var shown error
		if err != nil && !needRoot {
			shown = err
		}
		return snapshotsLoadedMsg{src: src, snaps: snaps, err: shown, needRoot: needRoot, seq: seq}
	}
}

func (t *snapshotsView) handleMsg(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case snapshotsLoadedMsg:
		if m.seq != t.loadSeq {
			return nil
		}
		t.loading = false
		t.src = m.src
		t.needRoot = m.needRoot
		t.all = m.snaps
		if m.err != nil {
			t.err = m.err.Error()
		} else {
			t.err = ""
		}
		t.applyFilter()
		return nil

	case snapshotsCaptureMsg:
		t.loading = false
		if m.err != nil {
			_ = os.Remove(m.path)
			return t.app.setStatus("snapshot command: "+m.err.Error(), true)
		}
		snaps, err := sys.ReadSnapshotCapture(m.path)
		_ = os.Remove(m.path)
		if err != nil {
			return t.app.setStatus("snapshot command: "+err.Error(), true)
		}
		t.needRoot = false
		t.all = snaps
		t.err = ""
		t.applyFilter()
		return t.app.setStatus(fmt.Sprintf("loaded %d snapshots", len(snaps)), false)

	case snapshotActionDoneMsg:
		if m.err != nil {
			return t.app.setStatus(fmt.Sprintf("%s: %v", m.action, m.err), true)
		}
		return tea.Batch(
			t.app.setStatus(m.action+": ok", false),
			t.load(),
		)
	}
	return nil
}

func (t *snapshotsView) selected() (sys.Snapshot, bool) {
	idx := t.table.Cursor()
	if idx < 0 || idx >= len(t.filtered) {
		return sys.Snapshot{}, false
	}
	return t.filtered[idx], true
}

func (t *snapshotsView) applyFilter() {
	prev := ""
	if snap, ok := t.selected(); ok {
		prev = snap.Key()
	}

	t.filtered = t.filtered[:0]
	for _, snap := range t.all {
		if t.filter.matches(snap.ID, snap.Type, snap.Date, snap.Description, snap.Config) {
			t.filtered = append(t.filtered, snap)
		}
	}

	rows := make([]table.Row, 0, len(t.filtered))
	for _, snap := range t.filtered {
		rows = append(rows, table.Row{
			snap.ID,
			snap.Type,
			shortDate(snap.Date),
			snap.Config,
			snap.Description,
		})
	}
	t.table.SetRows(rows)

	if prev != "" {
		for i, snap := range t.filtered {
			if snap.Key() == prev {
				t.table.SetCursor(i)
				return
			}
		}
	}
	t.table.SetCursor(0)
}

func shortDate(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 16 {
		return s[:16]
	}
	return s
}

func (t *snapshotsView) key(key tea.KeyMsg) tea.Cmd {
	if cmd, handled := t.filter.key(key, t.applyFilter); handled {
		return cmd
	}
	if moveTable(&t.table, key.String()) {
		return nil
	}

	switch key.String() {
	case "/":
		return t.filter.open()
	case "esc":
		if t.filter.clearIfSet() {
			t.applyFilter()
		}
		return nil
	case "R", "ctrl+r":
		if t.needRoot {
			return t.captureElevated()
		}
		return t.load()
	case "n":
		return t.newSnapshot()
	case "d":
		return t.deleteSnapshot()
	case "i":
		return t.rollbackHelp()
	}
	return nil
}

func (t *snapshotsView) captureElevated() tea.Cmd {
	if t.src.Tool == "" {
		return t.load()
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("arch-ops-snap-%d.csv", time.Now().UnixNano()))
	cmd, err := sys.SnapshotCaptureCommand(t.src, path)
	if err != nil {
		return t.app.setStatus(err.Error(), true)
	}
	t.loading = true
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return snapshotsCaptureMsg{path: path, err: err}
	})
}

func (t *snapshotsView) currentConfig() string {
	if t.src.Tool == "snapper" && len(t.src.Configs) > 0 {
		return t.src.Configs[0]
	}
	return "root"
}

func (t *snapshotsView) newSnapshot() tea.Cmd {
	if t.src.Tool == "" {
		return t.app.setStatus("install snapper or timeshift first", true)
	}
	src := t.src
	config := t.currentConfig()
	return t.app.openModal(newInput(t.app.th, "New snapshot", "Description", func(desc string) tea.Cmd {
		cmd, err := sys.SnapshotCreateCommand(src, config, desc)
		if err != nil {
			return t.app.setStatus(err.Error(), true)
		}
		action := "create snapshot"
		if src.Tool == "snapper" {
			action = "create snapshot (" + config + ")"
		}
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return snapshotActionDoneMsg{action: action, err: err}
		})
	}))
}

func (t *snapshotsView) deleteSnapshot() tea.Cmd {
	snap, ok := t.selected()
	if !ok {
		return t.app.setStatus("no snapshot selected", true)
	}
	if snap.Current {
		return t.app.setStatus("the current snapshot cannot be deleted", true)
	}
	src := t.src
	body := fmt.Sprintf("Delete snapshot %s?\n\nConfig: %s\nType: %s\nDate: %s\n%s\n\nThis cannot be undone.", snap.ID, snap.Config, snap.Type, shortDate(snap.Date), snap.Description)
	return t.app.openModal(newConfirm("Delete snapshot", body, func() tea.Cmd {
		cmd, err := sys.SnapshotDeleteCommand(src, snap)
		if err != nil {
			return t.app.setStatus(err.Error(), true)
		}
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return snapshotActionDoneMsg{action: "delete snapshot " + snap.ID, err: err}
		})
	}))
}

func (t *snapshotsView) rollbackHelp() tea.Cmd {
	snap, _ := t.selected()
	config := t.currentConfig()
	if snap.Config != "" {
		config = snap.Config
	}
	var body string
	if t.src.Tool == "timeshift" {
		name := snap.Date
		if name == "" {
			name = snap.ID
		}
		body = fmt.Sprintf(`Rollback with timeshift

  sudo timeshift --restore --snapshot %s

Timeshift restores from its own menu when no tag is given.
Reboot after the restore completes.

Check what a snapshot changes before you roll back:

  sudo timeshift --list
`, name)
	} else {
		id := snap.ID
		if id == "" {
			id = "<ID>"
		}
		compare := "<PRE>..<POST>"
		if snap.ID != "" {
			compare = snap.Type + " snapshot " + snap.ID
		}
		body = fmt.Sprintf(`Rollback with snapper

Snapper cannot roll back the running root filesystem in place.
Use one of these methods.

1. Boot a rescue shell or a Live ISO, mount the btrfs root and run:

   snapper -c %s rollback %s

2. Check what a pair of snapshots changes:

   snapper -c %s status %s

3. Undo a rollback (use the pre and post pair):

   snapper -c %s undochange <PRE>..<POST>

4. Read a file from a snapshot without rolling back:

   sudo mount -o subvol=@/.snapshots/%s/snapshot <target>

Reboot after rollback.`, config, id, config, compare, config, id)
	}
	return t.app.openModal(newInfo("Rollback help", body))
}

func (t *snapshotsView) View(w, h int) string {
	title := "Snapshots"
	if t.src.Tool != "" {
		title = "Snapshots · " + t.src.Tool
		if t.src.Tool == "snapper" && len(t.src.Configs) > 0 {
			title += " · " + strings.Join(t.src.Configs, ",")
		}
		title += fmt.Sprintf(" · %d", len(t.filtered))
	}
	focused := !t.filter.on
	innerW, innerH := w-2, h-2
	if innerW < 10 || innerH < 4 {
		return t.app.th.Panel(w, h, title, focused, "")
	}

	lines := make([]string, 0, 2)
	if t.filter.visible() {
		lines = append(lines, fit(t.filter.view(innerW), innerW))
	}

	tableH := max(2, innerH-len(lines))
	rowW := innerW - 10 // five columns, 1 cell of padding per side
	idW, typeW, dateW, cfgW := 5, 7, 17, 10
	descW := max(12, rowW-idW-typeW-dateW-cfgW)
	if idW+typeW+dateW+cfgW+descW != t.colWidth {
		t.colWidth = idW + typeW + dateW + cfgW + descW
		t.table.SetColumns([]table.Column{
			{Title: "ID", Width: idW},
			{Title: "TYPE", Width: typeW},
			{Title: "DATE", Width: dateW},
			{Title: "CONFIG", Width: cfgW},
			{Title: "DESCRIPTION", Width: descW},
		})
	}
	t.table.SetWidth(innerW)
	t.table.SetHeight(tableH)

	var body string
	switch {
	case t.needRoot:
		tool := t.src.Tool
		if tool == "" {
			tool = "the snapshot tool"
		}
		body = strings.Join(lines, "\n")
		if body != "" {
			body += "\n"
		}
		body += fit(t.app.th.Warn.Render("Root access is required to list snapshots."), innerW) + "\n\n" +
			fitBlock(wrapText(fmt.Sprintf("%s stores its list in a root-only location.\n\nPress R to load the list with %s.\nYou will get a password prompt, then the list appears here.\n\nYou can also start arch-ops snapshots as root.", tool, elevationName()), innerW), innerW, max(1, tableH))
	case t.src.Tool == "":
		body = fitBlock(wrapText(`No snapshot tool detected.

Install one of them:

  sudo pacman -S snapper
  sudo snapper -c root create-config /

  yay -S timeshift      (timeshift lives in the AUR)

Then press R to detect it again.`, innerW), innerW, max(1, tableH))
	case t.err != "":
		body = fit(t.app.th.Danger.Render(wrapText(t.err, innerW)), innerW) + "\n\n" +
			fit(t.app.th.Muted.Render("Press R to try again."), innerW)
	case len(t.filtered) == 0:
		body = fit(t.app.th.Muted.Render("No snapshots yet. Press n to create one."), innerW)
	default:
		body = strings.Join(lines, "\n")
		if body != "" {
			body += "\n"
		}
		body += t.table.View()
	}

	return t.app.th.Panel(w, h, title, focused, body)
}

func elevationName() string {
	if tool := sys.ElevationTool(); tool != "" {
		return tool
	}
	return "pkexec or sudo"
}
