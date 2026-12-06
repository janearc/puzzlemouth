# YAML and JSON Schema

`yamlfile.Read` is the YAML door for a Go type. It refuses unknown fields
and ambiguous documents, and reports the file and the offending line. An
integer field accepts `2.0` and refuses `2.5`. A null element requires a
type that can hold nil. For example, `[1, null, 3]` keeps all three
positions in `[]*int` and is refused for `[]int`. A refused read leaves
the caller's defaults intact. A mapping updates the fields supplied for an
existing map entry. If `prod` starts with port 443 and timeout 30, reading
`prod: {port: 8443}` keeps timeout 30. A supplied sequence replaces its
slice, and an explicit null clears a nullable value. The same update works
when `prod` is stored in `map[string]any` and its value is a `map[string]int`.
The updated value retains its concrete map type, so integer checks still apply.
A struct or pointer to a struct stored there also keeps its omitted fields.

Explicit map keys must remain distinct in the
Go key type. For example, `1` and `0x1` collide in a `map[int]string`,
and the error gives both key locations. In a typed YAML merge, explicit entries
win over inherited entries with the same Go key, and earlier merge sources
win over later sources. Only the winning value is decoded and type-checked.

A default pointer into an exported struct field continues to point at that
field in the updated value. This also applies to fields stored directly in
the destination struct. A default slice into an exported array field keeps
its offset, length, capacity, and shared storage with the updated array.

When the format belongs in a schema rather than in Go tags, compile a
JSON Schema once with `yamlfile.NewSchema(name, raw)`. Then call
`schema.Read(filename, yamlBytes)` for each input. The returned YAML node
retains its source locations for the application's domain checks.

The name identifies the schema and resolves its local references. It is
never a file to open or a URL to fetch. Bundle the schema with the program;
local `$defs` and references work, external resources are refused.

The schema reader accepts a single JSON-compatible YAML document with
explicit string keys. Duplicate keys, YAML merge keys, non-finite numbers,
and extra documents are errors. Numeric constraints use the supplied decimal
value. A maximum of `0.1` therefore refuses `0.10000000000000001`.

Validation reports the schema failure and the first failing value's
location. Relationships such as a named object existing, or a telescope
fitting inside its enclosure, still belong to the application.
