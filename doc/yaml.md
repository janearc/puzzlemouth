# YAML and JSON Schema

`yamlfile.Read` is the YAML door for a Go type. It refuses unknown fields
and ambiguous documents, and reports the file and the offending line.

When the format belongs in a schema rather than in Go tags, compile a
JSON Schema once with `yamlfile.NewSchema(name, raw)`. Then call
`schema.Read(filename, yamlBytes)` for each input. The returned YAML node
retains its source locations for the application's domain checks.

The name identifies the schema and resolves its local references. It is
never a file to open or a URL to fetch. Bundle the schema with the program;
local `$defs` and references work, external resources are refused.

The schema reader accepts a single JSON-compatible YAML document with
explicit string keys. Duplicate keys, YAML merge keys, non-finite numbers,
and extra documents are errors.

Validation reports the schema failure and the first failing value's
location. Relationships such as a named object existing, or a telescope
fitting inside its enclosure, still belong to the application.
