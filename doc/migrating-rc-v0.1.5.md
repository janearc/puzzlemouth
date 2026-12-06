# Migrating to rc-v0.1.5

## Reading a numbers file

Pass its path and bytes to `numbers.Read`. This checks required values,
duplicate names and source information before returning entries in file
order. Replace direct YAML decoding into `numbers.Numbers` with this call.

Use methods to inspect the result. For example, change `entry.Value` to
`entry.Value()`. The same change applies to Name, Unit, Says, Kind, By
and From. A picked entry's From method returns nil. For a measured entry,
`entry.From().Excerpt()` reads the optional surrounding quotation.
The source's Key, Where, Page and Text are also methods.

## Declaring positional arguments

Replace an Argument literal with the constructor for its input shape.
Use `pzm.Word("FILE")` for one word, `pzm.Rest("FILES")` for the remaining
words, and `pzm.Text("MESSAGE")` for a joined phrase. Append `.Optional()`
to permit omission. For example, `pzm.Rest("FILES").Optional()` accepts
zero or more file names. Handlers continue to read them with `call.Words("FILES")`.

## Registering a command

Replace `pzm.Command{...}` with `pzm.NewCommand(name, help, page, example, facts, run)`.
Add the optional settings with `WithShort`, `WithFlags`, `WithArguments`,
`WithExamples` and `WithAliases`. Each method returns a new declaration.
Pass that declaration to `tool.Declare`.

For example, a command with `Aliases: []verb.Name{"who"}` becomes
`command.WithAliases("who")`. Use `WithArguments()` for a command that
accepts no positional words. Omit it for a command that accepts free-form
arguments. The executable example in [verbs](verbs.md) shows a required word.

## Passing build stamps

Use `pzm.NewBuildInfo(build, built, who, sessions)` in place of a BuildInfo
literal with fields. The zero value still describes an unstamped executable.

## Reading a config declaration or line

When inspecting a schema, change field reads such as `setting.Key` and
`setting.In` to `setting.Key()` and `setting.In()`. The same applies
to Words, Help, Tail and Block. Each call to In returns a fresh slice.

Inside a custom SetLine method, read the input with `line.Words()`,
`line.Tail()` and `line.At()`. At counts lines from one. To exercise a
custom setter with the same input a tool receives, pass a config file
through the schema reader.

## Pacing workers

Change `share.New(share.Of{Cores: n})` to `share.New(n)`. The constructor
returns a pointer to a validated share, or nil and an error. Check the error
before calling Workers or Idler. A command handler still gets its budget
from `call.Share()`.

## Invocations and CPU examples

Build an invocation with `pzm.NewInvocation(input, output, diagnostics)`.
Use WithConfig, WithTerminal and WithExecutable for per-run overrides.
Replace `tool.AtTerminal(probe)` with an invocation that supplies the result
for that call. For example, use
`tool.Invoke(args, pzm.NewInvocation(in, out, errs).WithTerminal(true))`
in a terminal fixture. The program entry point can continue to call
`tool.Run(args, out, errs)` to detect the actual terminal.

A zero invocation reads EOF, discards output and has no terminal. Without
WithConfig it uses the tool’s normal config lookup. For a measured example,
start with `pzm.NewCPUWorkload(verb, args...)` and add WithStreams and
WithReport as needed.

Pass one workload for every heavy verb when calling `tool.Examples` or
`pzmtest.CheckProject`. The check dispatches the real handler and measures
completed idler units and CPU use. Game’s existing `TestGameToolExamples`
needs a workload for its heavy `check` verb when adopting this RC. See
[testing a consuming tool](testing.md).

## Test fixtures and services

Build a fixture with `pzmtest.NewFixture(args...)`. Apply WithInput,
WithConfig or WithTerminal as needed. Read the result via Code(), Output()
and Errors(). To declare a daemon, use `daemon.New(port)`, attach lifecycle
callbacks with WithHook and supply the reporter with WithReporter. In a
callback, use runtime.Logger() and runtime.Metrics().

When a handler stores its output in an explicitly typed variable, replace
`*output.Writer` with `pzm.Presentation`. It provides Write, Record,
Path, List and Finish.

## Reading example source

Replace repeated `verb.Shown(files, command)` calls with one
`verb.ExampleSources(files)` call. Look up each example by its Go function
name in the returned map. It includes examples with checked output in files
built for the current platform. Use `verb.Check(files, command)` when you
need a diagnostic for a missing, excluded, or unchecked example.
