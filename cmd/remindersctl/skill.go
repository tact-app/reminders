package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"go.octolab.org/tact/reminders/internal/buildinfo"
	"go.octolab.org/tact/reminders/internal/skill"
	"go.octolab.org/tact/reminders/skills"
)

// usageError is a usage error: a bad flag, argument or name. main exits
// with code 2 on it, as maintainer and the other OctoLab tools do.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func usage(err error) error { return usageError{err} }

// exitCode is the process exit code for an error that run returned.
func exitCode(err error) int {
	if errors.As(err, new(usageError)) {
		return 2
	}
	return 1
}

var agentNames = map[string]string{skill.ClaudeCode: "Claude Code", skill.Codex: "Codex"}

// agentSigils prefix a skill's name to invoke it in the agent.
var agentSigils = map[string]string{skill.ClaudeCode: "/", skill.Codex: "$"}

// skillOwner is the ownership skill.Inspect reports for a copy that
// remindersctl installed.
const skillOwner = "reminders"

// commit is the VCS revision the binary was built from.
var commit = func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && setting.Value != "" {
				return setting.Value
			}
		}
	}
	return "unknown"
}()

const skillHelp = `Usage: remindersctl skill COMMAND [options]

Shows or installs the agent skills for this release.

The cli skill teaches coding agents such as Claude Code and Codex to
use remindersctl; the sync skill moves reminders between Apple Reminders and
the vault. Both ship inside the binary and match its version. These commands
work offline and never contact the service.

show      print a skill's SKILL.md or one of its files
info      print the version, compatible range and digest of each skill
export    write the skills into a directory
install   install the skills for Claude Code or Codex
status    check the installed copies of the skills against this binary

Run remindersctl skill COMMAND --help for the options of a command.`

// bundle is a skill that ships with this binary.
type bundle struct {
	fsys    fs.FS
	name    string
	tool    string
	version string
	rng     string
	digest  string
}

func loadBundle(fsys fs.FS) (bundle, error) {
	b := bundle{fsys: fsys}
	text, err := fs.ReadFile(fsys, "SKILL.md")
	if err != nil {
		return b, err
	}
	fm, _, err := skill.ParseFrontmatter(string(text))
	if err != nil {
		return b, err
	}
	b.name, _ = fm.String("name")
	meta, _ := fm.Map("metadata")
	b.tool, b.version, b.rng = meta["tool"], meta["version"], meta["tool-version-range"]
	b.digest, err = skill.Digest(fsys)
	return b, err
}

// loadBundles reads the skills of this binary, the main skill first.
func loadBundles(list []fs.FS) ([]bundle, error) {
	all := make([]bundle, 0, len(list))
	for _, fsys := range list {
		b, err := loadBundle(fsys)
		if err != nil {
			return nil, err
		}
		all = append(all, b)
	}
	if len(all) == 0 {
		return nil, errors.New("the binary ships no skill")
	}
	return all, nil
}

// pick returns the skills named, in the binary's order; no names means all.
func pick(all []bundle, names []string) ([]bundle, error) {
	known := make([]string, 0, len(all))
	for _, b := range all {
		known = append(known, b.name)
	}
	for _, name := range names {
		if !slices.Contains(known, name) {
			return nil, usage(fmt.Errorf("unknown skill %q; use %s", name, strings.Join(known, " or ")))
		}
	}
	if len(names) == 0 {
		return all, nil
	}
	var list []bundle
	for _, b := range all {
		if slices.Contains(names, b.name) {
			list = append(list, b)
		}
	}
	return list, nil
}

var skillNames = strings.Join(skills.Names, ", ")

// listFlag is a flag that takes comma-separated values and may repeat.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(value string) error {
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			*l = append(*l, item)
		}
	}
	return nil
}

// skillFlags is the flag set of one skill command.
type skillFlags struct {
	*flag.FlagSet
	required []string
	changed  map[string]bool
}

func newSkillFlags(name, long, example string, stderr io.Writer) *skillFlags {
	f := &skillFlags{FlagSet: flag.NewFlagSet("skill "+name, flag.ContinueOnError)}
	f.SetOutput(stderr)
	f.Usage = func() {
		w := f.Output()
		_, _ = fmt.Fprintf(w, "Usage: remindersctl skill %s [options]\n\n%s\n\nOptions:\n", name, long)
		f.PrintDefaults()
		if example != "" {
			_, _ = fmt.Fprintf(w, "\nExamples:\n%s\n", example)
		}
	}
	return f
}

// parse parses args: any argument, unknown flag or missing required flag is
// a usage error; --help returns flag.ErrHelp.
func (f *skillFlags) parse(args []string) error {
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usage(err)
	}
	if f.NArg() > 0 {
		return usage(fmt.Errorf("unexpected arguments: %s", strings.Join(f.Args(), " ")))
	}
	f.changed = make(map[string]bool)
	f.Visit(func(fl *flag.Flag) { f.changed[fl.Name] = true })
	// -o is the shorthand of --output.
	f.changed["output"] = f.changed["output"] || f.changed["o"]
	var missing []string
	for _, name := range f.required {
		if !f.changed[name] {
			missing = append(missing, `"`+name+`"`)
		}
	}
	if len(missing) > 0 {
		return usage(fmt.Errorf("required flag(s) %s not set", strings.Join(missing, ", ")))
	}
	return nil
}

// runSkill runs remindersctl skill. asJSON is the global --json option,
// which info and status accept as well as their own.
func runSkill(args []string, out, stderr io.Writer, asJSON bool) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" || args[0] == "-help" {
		_, err := fmt.Fprintln(out, skillHelp)
		return err
	}
	load := func() ([]bundle, error) { return loadBundles(skills.All()) }
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "show":
		return skillShow(load, rest, out, stderr)
	case "info":
		return skillInfo(load, rest, out, stderr, asJSON)
	case "export":
		return skillExport(load, rest, out, stderr)
	case "install":
		return skillInstall(load, rest, out, stderr)
	case "status":
		return skillStatus(load, rest, out, stderr, asJSON)
	}
	return usage(fmt.Errorf("unknown command %q for remindersctl skill; see remindersctl skill --help", cmd))
}

func skillShow(load func() ([]bundle, error), args []string, out, stderr io.Writer) error {
	f := newSkillFlags("show", "Print a skill's SKILL.md or one of its files.", "", stderr)
	file := f.String("file", "SKILL.md", "`file` to print, a path inside the skill")
	name := f.String("skill", skills.Names[0], "`skill` to print: "+skillNames)
	if err := f.parse(args); err != nil {
		return err
	}
	all, err := load()
	if err != nil {
		return err
	}
	picked, err := pick(all, []string{*name})
	if err != nil {
		return err
	}
	b := picked[0]
	data, err := fs.ReadFile(b.fsys, *file)
	if err != nil {
		files, _ := skill.Files(b.fsys)
		return usage(fmt.Errorf("no file %q in the %s skill; choose one of: %s", *file, b.name, strings.Join(files, ", ")))
	}
	_, err = out.Write(data)
	return err
}

func skillInfo(load func() ([]bundle, error), args []string, out, stderr io.Writer, global bool) error {
	f := newSkillFlags("info", "Print the version, compatible range and digest of each skill.", "", stderr)
	var names listFlag
	f.Var(&names, "skill", "`list` of skills to print: "+skillNames+" (default all)")
	asJSON := f.Bool("json", global, "print one JSON object per skill")
	if err := f.parse(args); err != nil {
		return err
	}
	all, err := load()
	if err != nil {
		return err
	}
	picked, err := pick(all, names)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := newEncoder(out)
		for _, b := range picked {
			err := enc.Encode(struct {
				Name            string `json:"name"`
				Version         string `json:"version"`
				Range           string `json:"tool_version_range"`
				Digest          string `json:"digest"`
				DigestAlgorithm string `json:"digest_algorithm"`
				BinaryVersion   string `json:"binary_version"`
				BinaryCommit    string `json:"binary_commit"`
			}{b.name, b.version, b.rng, b.digest, skill.DigestAlgorithm, buildinfo.Version, commit})
			if err != nil {
				return err
			}
		}
		return nil
	}
	for _, b := range picked {
		_, _ = fmt.Fprintf(out, "%s skill:\n  version     : %s\n  range       : %s\n  digest      : %s\n",
			b.name, b.version, b.rng, b.digest)
	}
	_, err = fmt.Fprintf(out, "binary:\n  version     : %s\n  git hash    : %s\n", buildinfo.Version, commit)
	return err
}

func skillExport(load func() ([]bundle, error), args []string, out, stderr io.Writer) error {
	f := newSkillFlags("export",
		"Write the skills into a directory, each into a folder named after it, with an\n"+
			"ownership marker next to its SKILL.md: -o skills writes skills/cli and\n"+
			"skills/sync.\n\n"+
			"A new or empty folder is written. --replace replaces a copy that remindersctl\n"+
			"installed and nobody changed since; any other folder is left alone. A sync\n"+
			"folder of another tool is skipped unless --skill names sync. A directory\n"+
			"that holds a skill itself is refused: pass the directory that holds it.", "", stderr)
	var output string
	f.StringVar(&output, "output", "", "`directory` to write the skills into (required)")
	f.StringVar(&output, "o", "", "`directory`, the shorthand of -output")
	var names listFlag
	f.Var(&names, "skill", "`list` of skills to write: "+skillNames+" (default all)")
	replace := f.Bool("replace", false, "replace a copy that remindersctl installed earlier")
	f.required = []string{"output"}
	if err := f.parse(args); err != nil {
		return err
	}
	named := f.changed["skill"]
	all, err := load()
	if err != nil {
		return err
	}
	picked, err := pick(all, names)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	// A copy of a skill is not a directory of skills: writing the skills
	// into it would change it.
	for _, name := range []string{"SKILL.md", skill.MarkerFile} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return &skill.RefusedError{Reason: fmt.Sprintf(
				"%s holds a skill itself; pass the directory that holds the skills instead: remindersctl skill export -o %s",
				dir, filepath.Dir(dir))}
		}
	}
	failed := false
	for _, b := range picked {
		if _, err := place(out, all[0], b, filepath.Join(dir, b.name), *replace, named); err != nil {
			_, _ = fmt.Fprintf(out, "%v\n", err)
			failed = true
		}
	}
	if failed {
		return errors.New("the skills were not exported everywhere")
	}
	return nil
}

// place writes the skill b into dir. A folder named like an extra skill
// that holds another tool's skill is skipped with a note, unless --skill
// named the skill: then it is refused like any folder of another installer.
// It reports whether the skill is in place.
func place(out io.Writer, main, b bundle, dir string, replace, named bool) (bool, error) {
	if b.name != main.name && !named && occupied(dir) && !skill.OfTool(dir, main.tool) {
		_, err := fmt.Fprintf(out, "left %s alone: it holds a %s skill of another tool\n", dir, b.name)
		return false, err
	}
	marker := skill.Marker{Version: b.version, Commit: commit, Digest: b.digest}
	outcome, err := skill.Export(b.fsys, dir, marker, replace)
	if err != nil {
		return false, err
	}
	var format string
	switch outcome {
	case skill.Installed:
		format = "installed the %s skill %s into %s\n"
	case skill.Replaced:
		format = "replaced the skill in %[3]s with the %[1]s skill %[2]s\n"
	case skill.Unchanged:
		format = "%[3]s already holds the %[1]s skill %[2]s\n"
	}
	_, err = fmt.Fprintf(out, format, b.name, b.version, dir)
	return true, err
}

// occupied reports whether path exists and is not an empty directory.
func occupied(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return true
	}
	entries, err := os.ReadDir(path)
	return err != nil || len(entries) > 0
}

func checkAgents(agents []string) error {
	for _, agent := range agents {
		if _, ok := agentNames[agent]; !ok {
			return usage(fmt.Errorf("unknown agent %q; use %s", agent, strings.Join(skill.Agents, " or ")))
		}
	}
	return nil
}

func skillInstall(load func() ([]bundle, error), args []string, out, stderr io.Writer) error {
	f := newSkillFlags("install",
		"Install the skills for Claude Code or Codex: all of them, or the ones --skill\n"+
			"names.\n\n"+
			"Writes ~/.claude/skills/<skill> (or $CLAUDE_CONFIG_DIR/skills/<skill>) for\n"+
			"Claude Code and ~/.agents/skills/<skill> for Codex; with --project, the same\n"+
			"under the current directory. After upgrading remindersctl, run it again with\n"+
			"--replace. A directory from another installer is left alone; a sync\n"+
			"directory of another tool is skipped unless --skill names sync.",
		"  remindersctl skill install --agent claude-code\n"+
			"  remindersctl skill install --agent claude-code,codex --replace\n"+
			"  remindersctl skill install --agent codex --skill sync", stderr)
	var agents, names listFlag
	f.Var(&agents, "agent", "`list` of agents to install for: claude-code, codex (required)")
	f.Var(&names, "skill", "`list` of skills to install: "+skillNames+" (default all)")
	project := f.Bool("project", false, "install into the current directory instead of the user's skills")
	replace := f.Bool("replace", false, "replace a copy that remindersctl installed earlier")
	f.required = []string{"agent"}
	if err := f.parse(args); err != nil {
		return err
	}
	if err := checkAgents(agents); err != nil {
		return err
	}
	all, err := load()
	if err != nil {
		return err
	}
	picked, err := pick(all, names)
	if err != nil {
		return err
	}
	env, err := skill.LookupEnv()
	if err != nil {
		return err
	}
	named := f.changed["skill"]
	// loaded holds, per agent of the run, the skills it can load now.
	var (
		failed bool
		order  []string
		loaded = make(map[string][]string, len(agents))
	)
	for _, agent := range agents {
		for _, b := range picked {
			dir := env.Dir(agent, b.name, *project)
			_, _ = fmt.Fprintf(out, "%s: %s\n", agentNames[agent], dir)
			ok, err := place(out, all[0], b, dir, *replace, named)
			if err != nil {
				_, _ = fmt.Fprintf(out, "%v\n", err)
				failed = true
				continue
			}
			if ok && !slices.Contains(loaded[agent], b.name) {
				if len(loaded[agent]) == 0 {
					order = append(order, agent)
				}
				loaded[agent] = append(loaded[agent], b.name)
			}
		}
	}
	warnLegacyCLI(out, env, agents, picked)
	if failed {
		return errors.New("the skills were not installed everywhere")
	}
	if len(order) == 0 {
		return nil
	}
	hints := make([]string, 0, len(order))
	for _, agent := range order {
		sigil := agentSigils[agent]
		hints = append(hints, sigil+strings.Join(loaded[agent], " and "+sigil)+" in "+agentNames[agent])
	}
	_, err = fmt.Fprintf(out, "Start a new agent session to load the skills: %s.\n", strings.Join(hints, ", "))
	return err
}

// Old standalone copies can still be loaded alongside cli. Plugin contents
// are checked separately against the complete set of embedded skills.
func warnLegacyCLI(out io.Writer, env skill.Env, agents []string, picked []bundle) {
	for _, b := range picked {
		if b.name != "cli" {
			continue
		}
		for _, loc := range skill.Locations(env, b.tool, b.tool) {
			if loc.Scope != "plugin" && slices.Contains(agents, loc.Agent) && skill.OfTool(loc.Path, b.tool) {
				_, _ = fmt.Fprintf(out, "%s: old reminders skill at %s; check for edits and move it outside the skills directory after verifying cli.\n", agentNames[loc.Agent], loc.Path)
			}
		}
	}
}

// pluginGap is what a plugin of the tool lacks or holds beyond the skills of
// this binary.
type pluginGap struct {
	plugin         skill.Plugin
	missing, extra []string
}

func skillStatus(load func() ([]bundle, error), args []string, out, stderr io.Writer, global bool) error {
	f := newSkillFlags("status",
		"Check the installed copies of the skills against this binary.\n\n"+
			"Looks in the user's and the project's skills of Claude Code and Codex, and\n"+
			"in their reminders plugins. Fails when a copy is incompatible with this\n"+
			"binary, was changed after remindersctl installed it, or no copy exists for a\n"+
			"requested --agent: of the cli skill, or of a skill --skill names.\n"+
			"With --exact, also when a copy differs from this release or a plugin does\n"+
			"not hold exactly the skills of this binary. Duplicate copies, a sync\n"+
			"folder of another tool and a missing sync skill are only reported.\n"+
			"A dev or pseudo-version binary leaves compatibility unknown.", "", stderr)
	var agents, names listFlag
	f.Var(&agents, "agent", "`list` of agents to check: claude-code, codex (default all)")
	f.Var(&names, "skill", "`list` of skills to check: "+skillNames+" (default all)")
	exact := f.Bool("exact", false, "also fail when a copy differs from this release or a plugin lacks a skill")
	asJSON := f.Bool("json", global, "print one JSON record per copy")
	if err := f.parse(args); err != nil {
		return err
	}
	if err := checkAgents(agents); err != nil {
		return err
	}
	all, err := load()
	if err != nil {
		return err
	}
	picked, err := pick(all, names)
	if err != nil {
		return err
	}
	env, err := skill.LookupEnv()
	if err != nil {
		return err
	}
	requested := f.changed["agent"]
	if len(agents) == 0 {
		agents = skill.Agents
	}
	main := all[0]
	var (
		copies  []skill.Copy
		foreign []skill.Location
	)
	for _, b := range picked {
		for _, loc := range skill.Locations(env, main.tool, b.name) {
			switch {
			case !slices.Contains(agents, loc.Agent):
			case loc.Scope != "plugin" && !skill.OfTool(loc.Path, main.tool):
				foreign = append(foreign, loc)
			default:
				copies = append(copies, skill.Inspect(loc, b.digest, buildinfo.Version))
			}
		}
	}
	var gaps []pluginGap
	for _, p := range skill.Plugins(env, main.tool) {
		if !slices.Contains(agents, p.Agent) {
			continue
		}
		// A plugin holds exactly the skills of this binary, whatever --skill
		// picks.
		g := pluginGap{plugin: p}
		for _, b := range all {
			if !slices.Contains(p.Skills, b.name) {
				g.missing = append(g.missing, b.name)
			}
		}
		for _, name := range p.Skills {
			if _, err := pick(all, []string{name}); err != nil {
				g.extra = append(g.extra, name)
			}
		}
		if len(g.missing)+len(g.extra) > 0 {
			gaps = append(gaps, g)
		}
	}
	// A requested agent needs the cli skill and the skills --skill
	// names; other skills it lacks are only reported.
	required := []string{main.name}
	if f.changed["skill"] {
		required = names
	}
	if *asJSON {
		enc := newEncoder(out)
		for _, c := range copies {
			if err := enc.Encode(c); err != nil {
				return err
			}
		}
	} else {
		printStatus(out, picked, required, env, copies, foreign, gaps, agents)
		warnLegacyCLI(out, env, agents, picked)
	}
	return statusError(copies, gaps, agents, required, *exact, requested)
}

func printStatus(out io.Writer, picked []bundle, required []string, env skill.Env,
	copies []skill.Copy, foreign []skill.Location, gaps []pluginGap, agents []string) {
	for _, b := range picked {
		_, _ = fmt.Fprintf(out, "remindersctl %s ships the %s skill %s, %s\n", buildinfo.Version, b.name, b.version, b.digest)
	}
	if len(copies) == 0 {
		_, _ = fmt.Fprintln(out, "\nNo installed copies. Install them: remindersctl skill install --agent claude-code,codex")
	}
	home := func(path string) string { return strings.Replace(path, env.Home, "~", 1) }
	perSkill := make(map[[2]string]int)
	for _, c := range copies {
		perSkill[[2]string{c.Agent, c.Skill}]++
		where := home(c.Path)
		if c.Plugin != "" {
			where = c.Plugin + " " + where
		}
		if c.Symlink {
			where += " (symbolic link)"
		}
		_, _ = fmt.Fprintf(out, "\n%s %s: %s\n  %s\n", agentNames[c.Agent], c.Scope, where, describe(c))
		if len(c.AmbiguousVersions) > 0 {
			_, _ = fmt.Fprintf(out, "  Codex's pick among %s depends on the order on disk; remove the stale ones\n",
				strings.Join(c.AmbiguousVersions, ", "))
		}
		switch {
		case c.Integrity == "modified":
			_, _ = fmt.Fprintln(out, "  changed after remindersctl installed it; move it away and run remindersctl skill install")
		case c.Compatibility == "incompatible" && c.Ownership == skillOwner:
			_, _ = fmt.Fprintf(out, "  update it: remindersctl skill install --agent %s --replace\n", c.Agent)
		case c.Compatibility == "incompatible":
			_, _ = fmt.Fprintln(out, "  update it with the tool that installed it, or remove it and run remindersctl skill install")
		}
	}
	for _, loc := range foreign {
		_, _ = fmt.Fprintf(out, "\n%s %s: %s\n  a %s skill of another tool, not checked\n",
			agentNames[loc.Agent], loc.Scope, home(loc.Path), loc.Skill)
	}
	for _, g := range gaps {
		p := g.plugin
		for _, name := range g.missing {
			_, _ = fmt.Fprintf(out, "\n%s plugin %s holds no %s skill; update the plugin with %s's plugin manager.\n",
				agentNames[p.Agent], p.ID, name, agentNames[p.Agent])
		}
		for _, name := range g.extra {
			_, _ = fmt.Fprintf(out, "\n%s plugin %s holds the %s skill, which this binary does not ship.\n",
				agentNames[p.Agent], p.ID, name)
		}
	}
	// A skill that is not required is a note when it is missing for an agent
	// that has a required one; a plugin that lacks it is reported above.
	for _, agent := range agents {
		has := false
		for _, name := range required {
			has = has || perSkill[[2]string{agent, name}] > 0
		}
		for _, g := range gaps {
			has = has && g.plugin.Agent != agent
		}
		for _, b := range picked {
			if !has || slices.Contains(required, b.name) || perSkill[[2]string{agent, b.name}] > 0 || isForeign(foreign, agent, b.name) {
				continue
			}
			_, _ = fmt.Fprintf(out, "\n%s has no copy of the %s skill; add it: remindersctl skill install --agent %s --skill %s\n",
				agentNames[agent], b.name, agent, b.name)
		}
	}
	for _, agent := range skill.Agents {
		for _, b := range picked {
			if n := perSkill[[2]string{agent, b.name}]; n > 1 {
				_, _ = fmt.Fprintf(out, "\n%s loads %d copies of the %s skill; keep one to avoid mixing versions.\n",
					agentNames[agent], n, b.name)
			}
		}
	}
}

func isForeign(foreign []skill.Location, agent, name string) bool {
	for _, loc := range foreign {
		if loc.Agent == agent && loc.Skill == name {
			return true
		}
	}
	return false
}

func describe(c skill.Copy) string {
	facts := []string{"skill " + c.Version}
	if c.Version == "" {
		facts[0] = "unreadable SKILL.md"
	}
	facts = append(facts, map[string]string{
		"compatible":   "compatible with this binary",
		"incompatible": "incompatible with this binary",
		"unknown":      "compatibility unknown",
	}[c.Compatibility])
	switch c.ReleaseMatch {
	case "exact":
		facts = append(facts, "same as this release")
	case "unknown":
		facts = append(facts, "match with this release unknown")
	default:
		facts = append(facts, "differs from this release")
	}
	facts = append(facts, map[string]string{
		skillOwner: "installed by remindersctl",
		"external": "installed by another tool",
		"unknown":  "owner unknown",
	}[c.Ownership])
	if c.Integrity != "unknown" {
		facts = append(facts, c.Integrity)
	}
	return strings.Join(facts, ", ")
}

func statusError(copies []skill.Copy, gaps []pluginGap, agents, required []string, exact, requested bool) error {
	var problems []string
	found := make(map[[2]string]bool)
	for _, c := range copies {
		found[[2]string{c.Agent, c.Skill}] = true
		switch {
		case c.Compatibility == "incompatible":
			problems = append(problems, c.Path+" is incompatible with this binary")
		case c.Integrity == "modified":
			problems = append(problems, c.Path+" was changed after remindersctl installed it")
		case exact && len(c.AmbiguousVersions) > 0:
			problems = append(problems, c.Path+" may not be the copy Codex loads")
		case exact && c.ReleaseMatch != "exact":
			problems = append(problems, c.Path+" differs from this release")
		}
	}
	if exact {
		for _, g := range gaps {
			for _, name := range g.missing {
				problems = append(problems, fmt.Sprintf("the %s plugin %s holds no %s skill", agentNames[g.plugin.Agent], g.plugin.ID, name))
			}
			for _, name := range g.extra {
				problems = append(problems, fmt.Sprintf("the %s plugin %s holds the %s skill, which this binary does not ship", agentNames[g.plugin.Agent], g.plugin.ID, name))
			}
		}
	}
	if requested {
		for _, agent := range agents {
			for _, name := range required {
				if !found[[2]string{agent, name}] {
					problems = append(problems, fmt.Sprintf("no copy of the %s skill for %s", name, agentNames[agent]))
				}
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "; "))
}

func newEncoder(w io.Writer) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc
}
