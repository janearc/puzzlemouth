# changelog

## v0.1.8

added:

- `--completion zsh`, on every tool: a script that completes its verbs and
  flags, with their help. see doc/verbs.md.
- every test says what it proves and when it was added, by scrith's test
  schema.
- a banner for the readme: a shoebill, drawn by slayer. `doc/assets` holds
  the scene, the lettering and how to draw it again.

## v0.1.7

v0.1.6 is withdrawn: it turned `config.Line` and `numbers.Number` into
structs of exported fields, which broke every caller of v0.1.5's methods
(`Words`, `Tail`, `Value` and the rest), celestial v0.0.13 among them.
v0.1.7 keeps v0.1.5's API for both, and carries v0.1.6's additions.

changed:

- a verb's `--help` prints its page under its flags. examples that hold a
  verb's `--help` output take the page into their output.

added:

- `Tool.LegacyUnpaced` keeps a tool's heavy facts but gives its verbs no
  `--share` and asks no workload of them.
- `Command.Around` wraps a command's handler, which runs only after its
  syntax is valid. `Flag.LegacyLongAs` accepts a single-dash alias for a
  long flag, read under its canonical name.

- `verb.UntilEnded` says a verb runs until a person ends it, as a window
  does. the CPU check does not run it and refuses a workload for it. its
  `--help` says so, and that its `--share` is not measured.
- `verb.Delegated` says a verb's heavy work runs in another process that
  it waits on. it has no `--share`. it still needs a workload: the check
  runs the real handler and measures its own process, children apart.
  light there means no sustained work of its own. under one second of its
  own CPU it passes, since a start-up burst holds no core. past that,
  above 0.30 of a core is refused.

## v0.1.5

- Read the [RC migration guide](doc/migrating-rc-v0.1.5.md) for changes to the Go API.
- Declare bare aliases, optional flag values, legacy long flags, positional
  arguments and typed tool settings. Both agent-help spellings use one page.
- Cache declaration validation and help, and build only the selected dispatch
  path. Isolate mutable defaults and invocation state.
- Verify real CPU consumption and idler participation for every heavy verb.
- Add structured and assistive output, source-backed terminal manuals, service
  lifecycle and control commands, strict mock checks and a WASI unit runner.

## v0.1.4

added:

- `numbers.Source.Excerpt` records optional surrounding source text so
  applications can locate a short numeric value within its actual context.

- `yamlfile.NewSchema` compiles bundled JSON Schema for YAML input.
  `Schema.Read` validates a single document and retains its syntax tree
  and source locations. External references are refused without IO, by
  jsonschema's own loader with no scheme in it.
- a failed validation names the file, line and column of the value that
  failed. where the YAML has no node at the whole path, it is the
  nearest one, and the error says so.

changed:

- pzm needs go 1.27.3: yamlfile writes JSON with encoding/json/v2. a
  module built on pzm says go 1.27.3 or later in its go.mod.

fixed:

- a block's lines may be indented with tabs, spaces or both, as game
  has always read them; v0.1.2 refused a mix. only an indented line
  under no block is refused.
- a tool run with no HOME, as under cron or env -i, runs with pzm's
  defaults, and --who gives the error that found no home. v0.1.2
  refused to run at all. a config that is there and cannot be read is
  still refused.
- a refusal keeps the error behind it, and errors.Is and errors.As
  reach it: a LineSetter's own, a field's declaration, the YAML
  library's, each refused entry of a numbers file, a verb's failure.
  each was written out as text before. what is said is unchanged.
- some yaml functions didn't have comments so i grabbed me a mop and
  a bucket and a sharpie and i did the deed while remaining hilarious.

## v0.1.2

added:

- `config.NewSchema[File]() (*Schema[File], error)` makes, once, what a
  file of type File may say, from the config and help tags on its
  fields. it refuses every mistake in the declaration together, each
  named by its field, and returns nil.
- `config.Schema.Read(name, raw, into)` fills `into`, or refuses the
  whole file with every bad line named as `name:line: key: why` and
  leaves `into` as it was. what `into` held before are the defaults.
- `config.Schema.Settings()` lists the keys, with their words and help,
  in field order, for help pages and syntax files.
- `config.Line` and `config.LineSetter`: a field type that means more
  than its words reads its own line.
- `config.Setting` is now a plain struct with exported fields.
- a block may be indented with tabs, as with spaces. a tab mixed with
  spaces in one indent is refused, and so is a line that changes between
  tabs and spaces inside one block.
- `yamlfile.Read[T](name, raw, into)` reads a YAML file into a type, on
  gopkg.in/yaml.v3 with unknown keys refused. every refusal is at its
  true line number, and the file is named once.
- `verb.Width.SetLine` reads a width from a config line, for a field of
  type `verb.Width`.

changed, breaking:

- the whole config API is gone. `config.New`, `config.Block`,
  `Setting.UpTo`, `config.Unlimited`, `config.Words`, `config.Key`,
  `config.Help`, `config.Takes`, `config.Tail`, `config.NoTail`,
  `config.Entry` and its getters, and the old `config.Read` are removed.

  a tool declares a struct and calls `Schema.Read`. the older
  `config.Setting` was a different type; the name now belongs to the
  plain struct above.
- numbers is rewritten on yamlfile.
  - `numbers.Numbers` is a `[]Number`. `Number` and `Source` have
    exported fields, and the getters are removed (`Name()`, `Value()`,
    `Unit()`, `Says()`, `Kind()`, `From()`, `By()`, and `Source`'s `Key()`,
    `Where()`, `Page()`, `Text()`).
  - `Number.From` is a `*Source`, nil for a picked number.
  - `numbers.Read` returns `Numbers`, nil with the error on a refusal.
    every refusal is reported together and the file is named once.
  - `Numbers.Get` returns `(*Number, error)`, a pointer into the list,
    nil on a refusal. its error no longer names the file.
  - `Numbers.All` is removed: range over the list.
  - the names `yes`, `on`, `no`, `off`, `true`, `false`, `y` and `n` are
    no longer refused. yaml.v3 keeps them as written. a name that parses
    as a number in any base is still refused.
  - a file with an unknown key is now refused at its true line; the
    refusal comes from yamlfile and is reported alone.
  - go.uber.org/config is no longer a dependency.
- the host package is gone. `internal/host` and `host.Machine` are
  removed, so nothing outside pzm used them. `pzm.AtTerminal` stays.
- constructors that can fail return a pointer, nil with the error:
  `verb.New`, `verb.NewWithin` and `verb.NewFlag` return `*Verb` and
  `*Flag`. `verb.Check` and `verb.Shown` take `*Verb`.
- a config line that sets `help-width` twice, or `signer` for one name
  twice, is refused at its line with `file:line: key: why`. the text of
  every pzm config refusal changed to that form.

removed : `go.uber.org/config` and `go.uber.org/mock` as requirements, and the
`mocks` run in `.game`.
