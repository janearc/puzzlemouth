# Writing command output

Use one Call.Output() throughout a handler. Record(label, value) writes a
labelled value, List(label, items) writes a sequence, and Path(label, path)
writes a path. The same handle implements io.Writer for byte-exact data such
as JSON, binary streams and user-authored text. Call.Out remains the original
destination for existing handlers.

| Mode | Structured output |
| --- | --- |
| human | Wraps at the terminal width. At a terminal labels can be bold. Setting NO_COLOR disables that styling. |
| agent | Strips terminal escapes, collapses whitespace, omits repeated labels, shortens paths inside the current directory, and shows the first five list entries plus the omitted count. At successful completion it reports the bytes removed before the summary, if positive. |
| assistive | Writes each label and value in reading order, retaining every item. States should be expressed in words. |

Force a mode with --output-mode human, --output-mode agent or --output-mode
assistive. The shorthand --assistive-output selects assistive. An explicit
choice overrides automatic selection. PZM_ASSISTIVE_OUTPUT=1 also selects it.
On a terminal, TERM=dumb or a recognized screen reader selects assistive
output. Detection consults VoiceOver on macOS, the Windows screen-reader
setting, or the current user's Orca process on Linux. The environment override
also works for other readers and platforms. A pipe or either environment variable (`AI_AGENT`, `CLAUDECODE`)
selects agent mode. Other terminals use human mode.
