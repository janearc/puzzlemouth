# verbs

this is how a command built on pzm declares what it does, and what pzm
gives back. the design was decided on 2026-10-14. the end of this page
says what is built and what is not.

## declaring a command

Declare a command with NewCommand and pass it to Tool.Declare. Tool.Verb
remains available for existing declarations without named arguments. The
example below runs in the package tests. Its `greetName` handler writes
the value of `call.Words("NAME")` to `call.Out()`.

```go
facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.Light)
tool := pzm.NewTool("hi", "greets someone", pzm.BuildInfo{})
hello := pzm.NewCommand("hello", "says hello", "# Hello", "Example_command", facts, greetName)
name := pzm.Word("NAME")
tool.Declare(hello.WithArguments(name))
tool.Run([]string{"hello", "Ada"}, os.Stdout, os.Stderr)
```

## what a verb declares

- its name: lowercase words joined by hyphens, as `foo-bar`. its long
  flag is the name, `--foo-bar`.
- its short flag: one letter or digit, only where it earns its letter.
- one line of help for a person: seventy characters or fewer. the design
  also asks that it pass okapi. that check is not built.
- its detailed page: Markdown, shown after the synopsis and flags in
  command help and rendered in the manual by package visualdocs.
- any example function in its tests, with an `// Output:` comment. the
  tool’s test calls `tool.Examples` to check the declaration and example
  source. Go runs the example and compares its output. visualdocs includes
  that source in the manual. any file that go test leaves out on this build does not count.
- the example's name: `Example_fooBar` for the verb foo-bar. go vet
  refuses an example named for an identifier that is not there.
- its flags: switches, required or optional values, and lists. `doc/flags.md` has the
  rules.
- its facts: typed and not prose. made by `verb.NewFacts`. `doc/facts.md`
  has the rules. they say:
  - where it writes: nothing, its state directory, its config directory,
    the working tree, or a named place.
  - whether it changes or deletes what is already there.
  - whether it reaches outside the machine.
  - whether it needs a person: prompt, passphrase or confirmation.
  - whether it can hold a cpu or the gpu at full load.

## what pzm gives back

status: `--help`, `--agent-help`, `--dry-run` and `--share` are built,
`--share` as `doc/share.md` says. Package visualdocs renders a manual from the declarations.

- `--help` for a person. Use `tool help VERB` or `tool VERB --help` for
  the same detailed command page. `age` and `who` take no positional words.
- `--agent-help`, written by pzm from the facts. every tool has the same
  shape, so an agent learns it once. authors write no prose for
  agents.
- `--dry-run` on every verb that writes. its example must pass the flag
  to some call. pzm knows which verbs write from their facts. the check
  does not see which verb the call runs or what it writes. keeping to a
  dry run is the verb's job.
- `--share N` on every heavy verb. the verb's work is handed an idler and
  calls `Begin` before each unit and `Idle` afterward. The idler sleeps
  in proportion to the work. N is the total CPU budget in cores across workers.
- that is backoff. nice only reorders. the test helper runs the
  verb at a share of 0.25 and compares cpu time with wall time. any heavy
  workload that completes no units on its assigned idler fails `tool.Examples`.
- Tool.Markdown generates the manual with embedded example sources. Package visualdocs renders it for a terminal or writes Markdown to a pipe.

## Arguments and text

Declare positions with `Command.WithArguments` or with `Tool.Arguments`. The usage
line shows their names, for example `open NAME [TAG...]`. Read a position
with `Call.Words("NAME")`. A final rest position keeps each remaining word.
A final text position joins its words with spaces.

An empty `WithArguments()` permits zero positional words. Omitting the
declaration leaves free-form `[ARGS]`. Dispatch validates declared arity
before the handler runs. `Command.Around` wraps the handler for shared
setup and cleanup. Its returned handler runs only after parsing succeeds.

On a text command, put flags before the first positional word. With positions
`NAME TEXT...`, the call `write Ada --quiet hello` supplies the text
`--quiet hello`. A shell processes quotes, globs and expansions before Pzm
receives the arguments. Quote literal shell metacharacters, or pass argv
directly from Go.

## Proposed command scopes

The proposed `tool SCOPE VERB` form would group verbs one level deep, as
in `aws s3 cp`. Tool flags would apply everywhere and scope flags to the
verbs in that scope. The current RC dispatches verbs directly under the tool.

## config, and its seal

status: the config package is built. it has settings and a block one
level deep. it also reads a file in game's format. pzm reads a tool's
config, as doc/settings.md says.

`check-config`, `edit-config` and `seal` are not built. pzm refuses a
tool that names one.

- settings are declared like verbs. the file is read in game's format.
  each line is a key and its words. the tail follows ` :: ` with a space
  on each side. only the first one counts. `#` first on a line starts a
  comment. a block is indented with spaces, tabs or both.
- pzm bounces a file that does not conform, whole.
- every tool has `check-config [FILE]`. it says the file is sound, or it
  lists every bounce by line. it runs nothing and writes nothing.
- `seal` hashes the file and writes the seal as its last line, as a
  comment. there is no file beside it. people may sign instead, with
  `ssh-keygen -Y sign` in a config namespace. agents cannot sign. their
  seal is a hash with its session line.
- check-config says one of three things: sealed and unchanged, changed
  since it was sealed, or not sealed. it says "not sealed" and does not
  bounce. the tool may declare that its config must be sealed. the seal
  matters most on dotfiles, which no git is watching.
- `edit-config` follows visudo's pattern. it copies the file, opens
  `$EDITOR`, runs the check on exit, then seals the copy and renames it
  into place. it never installs a bounced copy.

## daemons are one binary with their tool

Package daemon implements the loopback lifecycle, hooks and control verbs.
The sealed-config reload behavior below remains a proposal.

decided 2026-10-14: `moth serve` is a verb. `edit-config`,
`check-config`, `status`, `health` and `logs` are verbs of the same
binary. so the daemon and its editor read one set of declared settings
through one check and one seal. they cannot disagree about a sound file.

the daemon watches its config's directory, since editors save by renaming
over the file. it reloads a change with a good seal. it refuses a change
that is unsealed or has a seal that does not match. it runs on the last
good config and says so in status, health and its logs.

this will come up again when a daemon needs rights its editing side
should not have. it will also come up when a client elsewhere should not
carry the whole binary. then it is decided again, on purpose.

## why the parts are typed

each part is its own type and New takes them in order. no variable of one
type can be passed as another. untyped literals still convert, on
purpose. making each part a struct would mean wrapping every literal, and
that costs more than it saves.

## Checking a declaration

A consuming tool can call `Tool.Check` to validate its names, flags, arguments
and facts. `Tool.Examples` also checks example source and the tool’s production
imports beneath the supplied root. Go runs the examples and compares their
output. Every verb that writes needs a dry-run example. Every heavy verb
needs a workload that dispatches its handler and measures CPU use at the
assigned share. See [testing](testing.md) and [CPU shares](share.md).

## Dispatch and exit status

With no arguments a tool shows its help. A tool with a declared `Bare` verb
runs that verb when both input and output are terminals. At an option boundary, `--help` requests help without running the verb.
A required flag value or a positional word after `--` can contain the literal
text `--help`. Both `help VERB` and `VERB --help` describe the same
verb. A bare alias such as `who` follows its declared target in either form.
The selector `--who` still names build provenance. An unknown help topic exits 2. The [bare invocation guide](bare.md) gives examples.

| Status | Meaning |
| --- | --- |
| 0 | The command or help request succeeded. |
| 1 | The selected handler or its output failed. |
| 2 | Pzm refused the declaration or invocation, or could not write help. |

A verb can be selected by name, long flag or declared shorthand. Before the
verb, its flags must belong to the verb eventually selected. Required flag
values own the following token, even when it looks like a verb or flag.
A standalone, unconsumed `--` ends option parsing. Optional values, aliases,
short clusters and single-dash long names have executable examples in the
[flags guide](flags.md). Each handler reads standard input from its Call.

## Reserved names and proposals

Pzm provides `--help`, `--agent-help`, `--age` and `--who`. A person using
zsh can have every tool complete its verbs and flags, with their help, by
adding a line for it to `.zshrc` after `compinit`:

    source <(demo --completion zsh)

A tool that declares its own `completion` keeps it. Pzm adds
`--dry-run` to verbs that write and `--share` to heavy verbs. Presentation
flags are available to all verbs. A production tool refuses a parsed or
populated standard Go flag registry.

The names `check-config`, `edit-config` and `seal` are reserved for proposed
config commands. Nested command scopes, sealed-config reload and okapi help
checks also remain proposals.
