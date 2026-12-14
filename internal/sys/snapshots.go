package sys

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ErrSnapshotRoot reports that listing requires administrator rights.
var ErrSnapshotRoot = errors.New("snapshot listing requires root")

// Snapshot is one snapper or timeshift snapshot.
type Snapshot struct {
	Config      string
	ID          string
	Type        string
	Date        string
	Description string
	Current     bool
}

// SnapshotSource describes the detected snapshot tool.
type SnapshotSource struct {
	Tool    string // "snapper", "timeshift" or ""
	Configs []string
}

// Key identifies a snapshot inside a config.
func (s Snapshot) Key() string {
	return s.Config + "/" + s.ID
}

// DetectSnapshots finds the available snapshot tool.
func DetectSnapshots() SnapshotSource {
	if Exists("snapper") {
		src := SnapshotSource{Tool: "snapper"}
		if out, err := Run(8*time.Second, "snapper", "--csvout", "list-configs"); err == nil {
			src.Configs = parseSnapperConfigs(out)
		}
		if len(src.Configs) == 0 {
			src.Configs = []string{"root"}
		}
		return src
	}
	if Exists("timeshift") {
		return SnapshotSource{Tool: "timeshift"}
	}
	return SnapshotSource{}
}

func parseSnapperConfigs(data string) []string {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil
	}
	var configs []string
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}
		first := strings.TrimSpace(row[0])
		if i == 0 || strings.EqualFold(first, "config") {
			continue
		}
		configs = append(configs, first)
	}
	return configs
}

// runSudoFallback runs a command and retries once through passwordless sudo.
// denied reports that both attempts failed on permissions.
func runSudoFallback(timeout time.Duration, name string, args ...string) (out string, err error, denied bool) {
	out, err = Run(timeout, name, args...)
	if err == nil {
		return out, nil, false
	}
	fallback, ferr := RunSudoN(timeout, name, args...)
	if ferr == nil {
		return fallback, nil, false
	}
	return out, err, PermissionDenied(err.Error()) || PermissionDenied(ferr.Error())
}

// ListSnapshots lists snapshots for the detected tool. It falls back to a
// passwordless sudo call when the current user cannot read the snapshots.
func ListSnapshots(src SnapshotSource) ([]Snapshot, error) {
	switch src.Tool {
	case "snapper":
		var out []Snapshot
		var needRoot bool
		var lastErr error
		for _, cfg := range src.Configs {
			data, err, denied := runSudoFallback(20*time.Second, "snapper", "--csvout", "-c", cfg, "list")
			if err != nil {
				needRoot = needRoot || denied
				lastErr = err
				continue
			}
			out = append(out, ParseSnapperCSV(data)...)
		}
		if len(out) == 0 {
			if needRoot {
				return nil, ErrSnapshotRoot
			}
			if lastErr != nil {
				return nil, lastErr
			}
		}
		return out, nil
	case "timeshift":
		data, err, denied := runSudoFallback(30*time.Second, "timeshift", "--list")
		if err != nil {
			if denied {
				return nil, ErrSnapshotRoot
			}
			return nil, err
		}
		return ParseTimeshiftList(data), nil
	}
	return nil, errors.New("neither snapper nor timeshift is installed")
}

// ParseSnapperCSV parses one or more concatenated "snapper --csvout list"
// outputs. Header rows are detected so multiple configs may be merged.
func ParseSnapperCSV(data string) []Snapshot {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil
	}

	col := map[string]int{}
	var out []Snapshot
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(row[0]), "config") {
			col = map[string]int{}
			for i, name := range row {
				col[strings.ToLower(strings.TrimSpace(name))] = i
			}
			continue
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		id := get("number")
		if _, err := strconv.Atoi(id); err != nil {
			continue
		}
		config := get("config")
		if config == "" {
			config = strings.TrimSpace(row[0])
		}
		snap := Snapshot{
			Config:      config,
			ID:          id,
			Type:        get("type"),
			Date:        get("date"),
			Description: get("description"),
		}
		if snap.Type == "" {
			snap.Type = "single"
		}
		if pre := get("pre-number"); (snap.Type == "pre" || snap.Type == "post") && pre != "" && pre != id {
			snap.Description = strings.TrimSpace(snap.Description + " (pre " + pre + ")")
		}
		if id == "0" {
			snap.Current = true
			if snap.Description == "" {
				snap.Description = "current system"
			}
		}
		out = append(out, snap)
	}
	return out
}

// ParseTimeshiftList parses "timeshift --list" output.
func ParseTimeshiftList(data string) []Snapshot {
	var out []Snapshot
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if _, err := strconv.Atoi(fields[0]); err != nil {
			continue
		}
		nameIdx := -1
		for i := 1; i < len(fields); i++ {
			if strings.HasPrefix(fields[i], "20") && strings.Contains(fields[i], "_") {
				nameIdx = i
				break
			}
		}
		if nameIdx < 0 {
			continue
		}
		snap := Snapshot{
			Config: "timeshift",
			ID:     fields[0],
			Date:   fields[nameIdx],
			Type:   "single",
		}
		if nameIdx+1 < len(fields) && fields[nameIdx+1] != "" {
			snap.Type = strings.ToLower(fields[nameIdx+1])
		}
		if nameIdx+2 < len(fields) {
			snap.Description = strings.Join(fields[nameIdx+2:], " ")
		}
		out = append(out, snap)
	}
	return out
}

// SnapshotCaptureCommand builds a command that writes the snapshot list of
// every config to outPath. The command runs with administrator rights so the
// UI can read snapshots that the user cannot access directly.
func SnapshotCaptureCommand(src SnapshotSource, outPath string) (*exec.Cmd, error) {
	var body string
	switch src.Tool {
	case "snapper":
		body = `snapper --csvout list-configs 2>/dev/null | tail -n +2 | cut -d, -f1 | ` +
			`while read -r c; do snapper --csvout -c "$c" list; done`
	case "timeshift":
		body = "timeshift --list"
	default:
		return nil, errors.New("neither snapper nor timeshift is installed")
	}
	return PrivilegedShell(fmt.Sprintf("%s > %s 2>&1", body, Quote(outPath)))
}

// ReadSnapshotCapture parses a capture file written by SnapshotCaptureCommand.
func ReadSnapshotCapture(path string) ([]Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if snaps := ParseSnapperCSV(text); len(snaps) > 0 {
		return snaps, nil
	}
	if snaps := ParseTimeshiftList(text); len(snaps) > 0 {
		return snaps, nil
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("the snapshot command returned no data")
	}
	return nil, errors.New(FirstLine(text))
}

// SnapshotCreateCommand builds a manual snapshot command.
func SnapshotCreateCommand(src SnapshotSource, config, description string) (*exec.Cmd, error) {
	if description == "" {
		description = "arch-ops manual snapshot"
	}
	switch src.Tool {
	case "snapper":
		return Privileged("snapper", "-c", config, "create", "-d", description)
	case "timeshift":
		return Privileged("timeshift", "--create", "--comments", description, "--scripted")
	}
	return nil, errors.New("neither snapper nor timeshift is installed")
}

// SnapshotDeleteCommand builds a snapshot delete command.
func SnapshotDeleteCommand(src SnapshotSource, snap Snapshot) (*exec.Cmd, error) {
	if snap.Current {
		return nil, errors.New("the current snapshot cannot be deleted")
	}
	switch src.Tool {
	case "snapper":
		return Privileged("snapper", "-c", snap.Config, "delete", snap.ID)
	case "timeshift":
		name := snap.Date
		if name == "" {
			name = snap.ID
		}
		return Privileged("timeshift", "--delete", "--snapshot", name, "--scripted")
	}
	return nil, errors.New("neither snapper nor timeshift is installed")
}
