package cli

// These names also bind the commands and flags advertised in the read set.
const (
	statusCommand  = "status"
	logCommand     = "log"
	previewCommand = "preview"
	syncCommand    = "sync"
	versionCommand = "version"
	stateCommand   = "state"
	showCommand    = "show"

	refreshFlagName   = "refresh"
	pathFlagName      = "path"
	workspaceFlagName = "workspace"
	inspectFlagName   = "inspect"
	allFlagName       = "all"

	targetWorktree = "worktree"
	targetNone     = "none"
)

type readSchema struct {
	Command      string   `json:"command"`
	Schema       string   `json:"schema"`
	Target       string   `json:"target"`
	Remote       bool     `json:"remote"`
	NetworkFlags []string `json:"network_flags"`
	LocalFlags   []string `json:"local_flags"`
	LocalEffects []string `json:"local_effects"`
}

// observationReadSchemas follows the read-set order in docs/cli-json.md.
var observationReadSchemas = [...]readSchema{
	{
		Command: statusCommand, Schema: "sanho.status/v1", Target: targetWorktree, Remote: true,
		NetworkFlags: []string{"--" + refreshFlagName}, LocalEffects: []string{"cache", "lock"},
	},
	{
		Command: logCommand, Schema: "sanho.log/v1", Target: targetWorktree, Remote: true,
		NetworkFlags: []string{"--" + refreshFlagName}, LocalFlags: []string{"--" + pathFlagName, "--" + workspaceFlagName},
	},
	{
		Command: previewCommand, Schema: "sanho.preview/v1", Target: targetWorktree, Remote: true,
		NetworkFlags: []string{"--" + refreshFlagName}, LocalEffects: []string{"cache", "lock"},
	},
	{
		Command: syncCommand + " --" + inspectFlagName, Schema: "sanho.sync-inspect/v1", Target: targetWorktree, Remote: true,
		LocalEffects: []string{"cache"},
	},
	{Command: versionCommand, Schema: "sanho.version/v1", Target: targetNone, Remote: true},
	{
		Command: stateCommand + " --" + allFlagName, Schema: "sanho.state/v1", Target: targetNone,
		LocalEffects: []string{"lock"},
	},
	{
		Command: showCommand, Schema: "sanho.show/v1", Target: targetWorktree,
		NetworkFlags: []string{"--" + refreshFlagName}, LocalFlags: []string{"--" + pathFlagName},
	},
}

type versionContractJSON struct {
	versionJSON
	ObservationReadsHardened bool            `json:"observation_reads_hardened"`
	ReadSchemas              []readSchema    `json:"read_schemas"`
	Errors                   []errorMetadata `json:"errors"`
}

func newVersionContract(identity versionJSON) versionContractJSON {
	reads := observationReadSchemas
	for i := range reads {
		row := &reads[i]
		row.NetworkFlags = orEmpty(row.NetworkFlags)
		row.LocalFlags = orEmpty(row.LocalFlags)
		row.LocalEffects = orEmpty(row.LocalEffects)
	}
	return versionContractJSON{
		versionJSON:              identity,
		ObservationReadsHardened: false,
		ReadSchemas:              reads[:],
		Errors:                   contractErrorMetadata[:],
	}
}
