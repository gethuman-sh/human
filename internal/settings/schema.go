// Package settings exposes the .humanconfig configuration surface as a
// uniform, addressable set of leaves so UI surfaces (desktop settings view,
// command palette) can render and edit any setting without knowing provider
// packages. The hand-written registry below is the single source of truth:
// it must list exactly the mapstructure keys the provider Config structs
// declare, because reads flatten what viper parses and writes address the
// same keys in the YAML file.
//
// The package deliberately imports no provider packages — sections are read
// generically — so the tracker abstraction layer stays provider-agnostic.
package settings

// FieldType classifies a leaf for form rendering and value validation.
type FieldType string

const (
	TypeString     FieldType = "string"
	TypeSecret     FieldType = "secret" // masked on read, write-only
	TypeBool       FieldType = "bool"
	TypeStringList FieldType = "stringlist"
	TypeIntList    FieldType = "intlist"
	TypeInt        FieldType = "int"
	TypeEnum       FieldType = "enum"
)

// The board dimming range, duplicated from internal/appearance rather than
// imported: this package deliberately describes the config file and imports
// no feature packages.
const (
	appearanceMinDim = 5
	appearanceMaxDim = 100
)

// Field describes one editable leaf of a config entry.
type Field struct {
	Key   string // YAML/mapstructure key, e.g. "token"
	Label string
	Type  FieldType
	Enum  []string // valid values for TypeEnum
	// Min/Max bound a TypeInt field. BOTH zero means unbounded, so every
	// existing int field keeps accepting whatever it accepted before. A bounded
	// field rejects an out-of-range save rather than storing a value its
	// consumer would silently ignore — the settings row surfaces the error
	// inline (settingsview.ts commitRow -> showRowError).
	//
	// Zero itself always passes: clearing an int row in the settings page sends
	// 0 (settingsview.ts parseInput), and that is the only way to unset an
	// override, so a bounded field must read 0 as "use the default" rather than
	// refuse the reset.
	Min             int
	Max             int
	RestartRequired bool   // change only takes effect after a daemon restart
	Description     string // drives search/palette matching
}

// Group is one YAML section: a named-instance list (linears, jiras, …), a
// singleton mapping (vault, proxy, …), or a top-level scalar (project).
type Group struct {
	Section string // YAML key: "linears", "vault", "project"
	Label   string // "Linear"
	Kind    string // provider kind for display badges; "" for non-providers
	IsList  bool
	Scalar  bool // top-level scalar — Fields has exactly one pseudo-field
	Fields  []Field
}

// FieldByKey returns the group's field with the given key.
func (g Group) FieldByKey(key string) (Field, bool) {
	for _, f := range g.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// SectionDef is one sidebar section of the settings view.
type SectionDef struct {
	Key    string // "trackers"
	Label  string // "Trackers"
	Groups []Group
}

// Registry returns the full settings schema in UI order. The returned slice
// is shared package state — callers must treat it as read-only.
func Registry() []SectionDef {
	return registry
}

var registry = buildRegistry()

// trackerFields assembles the common tracker instance shape around the
// provider-specific credential/extra fields, keeping the seven tracker
// sections in lockstep with the provider Config structs.
func trackerFields(credentials []Field, extra ...Field) []Field {
	fields := []Field{
		{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name — identity for env vars and settings paths"},
		{Key: "url", Label: "URL", Type: TypeString, Description: "API base URL"},
	}
	fields = append(fields, credentials...)
	fields = append(fields, extra...)
	fields = append(fields,
		Field{Key: "description", Label: "Description", Type: TypeString, Description: "What this tracker is used for"},
		Field{Key: "role", Label: "Role", Type: TypeEnum, Enum: []string{"pm", "engineering"}, Description: "Topology role: pm or engineering — distinct trackers per role keep separate engineering tickets; a single tracker carries the whole ticket lifecycle"},
		Field{Key: "safe", Label: "Safe mode", Type: TypeBool, Description: "Block destructive operations (deletes)"},
		Field{Key: "projects", Label: "Projects", Type: TypeStringList, Description: "Project keys the board indexes and shows (empty = show all work)"},
		Field{Key: "create_in", Label: "File new tickets in", Type: TypeString, Description: "Where new tickets are filed (defaults to the first indexed project) — set this to file into one place while the board shows all work"},
	)
	return fields
}

// unifiedTrackerFields describes an entry in the single trackers: list. It is
// the union of every backend's fields: one list must be able to describe any of
// them, and which one is answered by kind rather than by which section the entry
// sits in.
func unifiedTrackerFields() []Field {
	fields := []Field{
		{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name — identity for env vars and settings paths"},
		{Key: "kind", Label: "Kind", Type: TypeEnum,
			Enum:        []string{"jira", "github", "gitlab", "linear", "shortcut", "azuredevops", "clickup"},
			Description: "Which backend this entry configures"},
		{Key: "url", Label: "URL", Type: TypeString, Description: "API base URL"},
	}
	fields = append(fields, tokenField()...)
	return append(fields,
		Field{Key: "user", Label: "User", Type: TypeString, Description: "Jira account email (Jira only)"},
		Field{Key: "key", Label: "API key", Type: TypeSecret, Description: "API key — Jira uses this instead of a token"},
		Field{Key: "org", Label: "Organization", Type: TypeString, Description: "Azure DevOps organization"},
		Field{Key: "team_id", Label: "Team ID", Type: TypeString, Description: "ClickUp team (workspace) id"},
		Field{Key: "description", Label: "Description", Type: TypeString, Description: "What this tracker is used for"},
		Field{Key: "role", Label: "Role", Type: TypeEnum, Enum: []string{"pm", "engineering"}, Description: "Topology role: pm or engineering"},
		Field{Key: "safe", Label: "Safe mode", Type: TypeBool, Description: "Block destructive operations (deletes)"},
		Field{Key: "projects", Label: "Projects", Type: TypeStringList, Description: "Project keys the board indexes and shows (empty = show all work)"},
		Field{Key: "create_in", Label: "File new tickets in", Type: TypeString, Description: "Where new tickets are filed (defaults to the first indexed project)"},
	)
}

func tokenField() []Field {
	return []Field{{Key: "token", Label: "API token", Type: TypeSecret, Description: "API token — literal or 1pw:// vault reference"}}
}

// forgeFields describes one forges: entry — a code host used only to open pull
// requests. No projects, no role, no safe mode: a forge holds no issues, which
// is the whole point of declaring one.
func forgeFields() []Field {
	return []Field{
		{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name — identity for env vars and settings paths"},
		{Key: "kind", Label: "Kind", Type: TypeString, Description: "Forge kind (github); defaulted, and present so the section can grow"},
		{Key: "url", Label: "URL", Type: TypeString, Description: "API base URL"},
		{Key: "token", Label: "API token", Type: TypeSecret, Description: "API token — literal or 1pw:// vault reference"},
	}
}

func buildRegistry() []SectionDef {
	return []SectionDef{
		{
			Key: "project", Label: "Project",
			Groups: []Group{
				{
					Section: "project", Label: "Project", Scalar: true,
					Fields: []Field{{
						Key: "project", Label: "Project name", Type: TypeString, RestartRequired: true,
						Description: "Project name used by the daemon's project registry",
					}},
				},
				{
					Section: "bot", Label: "Bot identity",
					Fields: []Field{
						{Key: "name", Label: "Name", Type: TypeString,
							Description: "Git author/committer name for agent commits (default humanbot)"},
						{Key: "email", Label: "Email", Type: TypeString,
							Description: "Git author/committer email for agent commits"},
					},
				},
			},
		},
		{
			Key: "appearance", Label: "Appearance",
			Groups: []Group{{
				Section: "ui", Label: "Board appearance",
				Fields: []Field{{
					Key: "dim_percent", Label: "Not-mine card dimming", Type: TypeInt,
					Min: appearanceMinDim, Max: appearanceMaxDim,
					Description: "How visible a card owned by someone else is, in percent of full opacity (5–100). 100 turns the dimming off. Clear the field to return to the shipped default of 35.",
				}, {
					Key: "bug_finding_mode", Label: "Bug finding mode", Type: TypeBool,
					Description: "Show only the Bugs pane (bugs, security, gardening); the workflow board and the Features view are hidden. Takes effect on the next board refresh.",
				}},
			}},
		},
		{
			Key: "trackers", Label: "Trackers",
			Groups: []Group{
				// The unified list first, because it is the shape a config
				// written today uses ([SC-3874]). Its fields are the union of
				// what the backends need — one list has to be able to describe
				// any of them — and `kind` is what says which.
				{Section: "trackers", Label: "Trackers (any backend)", IsList: true, Fields: unifiedTrackerFields()},
				{Section: "jiras", Label: "Jira", Kind: "jira", IsList: true, Fields: trackerFields([]Field{
					{Key: "user", Label: "User", Type: TypeString, Description: "Jira account email"},
					{Key: "key", Label: "API key", Type: TypeSecret, Description: "API key — literal or 1pw:// vault reference"},
				})},
				{Section: "githubs", Label: "GitHub", Kind: "github", IsList: true, Fields: trackerFields(tokenField())},
				{Section: "gitlabs", Label: "GitLab", Kind: "gitlab", IsList: true, Fields: trackerFields(tokenField())},
				{Section: "linears", Label: "Linear", Kind: "linear", IsList: true, Fields: trackerFields(tokenField())},
				{Section: "shortcuts", Label: "Shortcut", Kind: "shortcut", IsList: true, Fields: trackerFields(tokenField())},
				{Section: "azuredevops", Label: "Azure DevOps", Kind: "azuredevops", IsList: true, Fields: trackerFields(tokenField(),
					Field{Key: "org", Label: "Organization", Type: TypeString, Description: "Azure DevOps organization"})},
				{Section: "clickups", Label: "ClickUp", Kind: "clickup", IsList: true, Fields: trackerFields(tokenField(),
					Field{Key: "team_id", Label: "Team ID", Type: TypeString, Description: "ClickUp team (workspace) id"})},
			},
		},
		{
			// Forges are their own section because they are their own domain: an
			// entry here contributes no issue tracker, shares no type with one, and
			// is loaded by internal/forge rather than internal/tracker ([SC-3876]).
			Key: "forges", Label: "Forges",
			Groups: []Group{
				{Section: "forges", Label: "Forge", Kind: "github", IsList: true, Fields: forgeFields()},
			},
		},
		{
			Key: "knowledge", Label: "Knowledge",
			Groups: []Group{
				{Section: "notions", Label: "Notion", Kind: "notion", IsList: true, Fields: knowledgeFields(tokenField())},
				{Section: "figmas", Label: "Figma", Kind: "figma", IsList: true, Fields: knowledgeFields(tokenField())},
				{Section: "amplitudes", Label: "Amplitude", Kind: "amplitude", IsList: true, Fields: knowledgeFields([]Field{
					{Key: "key", Label: "API key", Type: TypeSecret, Description: "API key — literal or 1pw:// vault reference"},
					{Key: "secret", Label: "API secret", Type: TypeSecret, Description: "API secret — literal or 1pw:// vault reference"},
				})},
			},
		},
		{
			Key: "messaging", Label: "Messaging",
			Groups: []Group{
				{Section: "slacks", Label: "Slack", Kind: "slack", IsList: true, Fields: []Field{
					{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name"},
					{Key: "token", Label: "Bot token", Type: TypeSecret, Description: "Bot token — literal or 1pw:// vault reference"},
					{Key: "channel", Label: "Channel", Type: TypeString, Description: "Default channel"},
					{Key: "description", Label: "Description", Type: TypeString},
				}},
				{Section: "telegrams", Label: "Telegram", Kind: "telegram", IsList: true, Fields: []Field{
					{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name"},
					{Key: "token", Label: "Bot token", Type: TypeSecret, Description: "Bot token — literal or 1pw:// vault reference"},
					{Key: "description", Label: "Description", Type: TypeString},
					{Key: "allowed_users", Label: "Allowed users", Type: TypeIntList, Description: "Telegram user ids allowed to talk to the bot"},
					{Key: "allowed_chats", Label: "Allowed chats", Type: TypeIntList, Description: "Group chat ids allowed to dispatch messages"},
					{Key: "notify_chat_id", Label: "Notify chat", Type: TypeInt, Description: "Chat id for proactive notifications"},
				}},
			},
		},
		{
			Key: "vault", Label: "Vault",
			Groups: []Group{{
				Section: "vault", Label: "Vault",
				Fields: []Field{
					{Key: "provider", Label: "Provider", Type: TypeEnum, Enum: []string{"1password", "1pw"}, RestartRequired: true,
						Description: "Secret vault provider resolving 1pw:// references"},
					{Key: "account", Label: "Account", Type: TypeString, RestartRequired: true,
						Description: "Vault account name (1Password sidebar name)"},
				},
			}},
		},
		{
			Key: "daemon", Label: "Daemon",
			Groups: []Group{
				{Section: "proxy", Label: "Proxy", Fields: []Field{
					{Key: "mode", Label: "Mode", Type: TypeEnum, Enum: []string{"allowlist", "blocklist"}, Description: "Network proxy policy mode"},
					{Key: "domains", Label: "Domains", Type: TypeStringList, Description: "Domains the proxy policy applies to"},
					{Key: "intercept", Label: "Intercept", Type: TypeStringList, Description: "Domains to MITM for traffic logging"},
				}},
				{Section: "policies", Label: "Policies", Fields: []Field{
					{Key: "block", Label: "Block", Type: TypeStringList, Description: "Tracker operations to block"},
					{Key: "confirm", Label: "Confirm", Type: TypeStringList, Description: "Tracker operations requiring confirmation"},
				}},
				{Section: "devcontainer", Label: "Devcontainer", Fields: []Field{
					{Key: "configdir", Label: "Config dir", Type: TypeString, Description: "Devcontainer config directory"},
				}},
				{Section: "power", Label: "Power", Fields: []Field{
					{Key: "inhibit_sleep", Label: "Inhibit sleep while agents run", Type: TypeBool,
						Description: "Hold a systemd suspend block while any agent runs so an auto-suspending desktop cannot freeze the factory (Linux/systemd only)"},
				}},
				{Section: "caches", Label: "Cache volumes", Kind: "cache", IsList: true, Fields: []Field{
					{Key: "name", Label: "Name", Type: TypeString, Description: "Named volume suffix (mounted as human-cache-<name>)"},
					{Key: "path", Label: "Container path", Type: TypeString, Description: "Absolute path inside agent containers to keep warm across runs"},
				}},
			},
		},
	}
}

// knowledgeFields is the shared shape of knowledge connector instances.
func knowledgeFields(credentials []Field) []Field {
	fields := []Field{
		{Key: "name", Label: "Name", Type: TypeString, Description: "Instance name"},
		{Key: "url", Label: "URL", Type: TypeString, Description: "API base URL"},
	}
	fields = append(fields, credentials...)
	fields = append(fields, Field{Key: "description", Label: "Description", Type: TypeString})
	return fields
}
