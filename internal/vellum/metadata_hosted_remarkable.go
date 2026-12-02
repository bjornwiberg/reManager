//go:build remarkable

package vellum

// veManager on the tablet does not use reManager's hosted metadata (remanager.io is reManager's own service): it keeps the embedded
// fallback_remanager.json, whose hooks and virtuals are the same, and the maintenance commands are compiled in (maintenance_commands.go).
// The empty URL makes the fetch fail at once, without a request, and Load keeps the fallback.
const RemanagerMetadataURL = ""
