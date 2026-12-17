module github.com/hglasswater-boop/revision

// The change-token rules here were read from the reference application's source and confirmed by direct
// measurement on both kinds of host (evidence/ carries those records). Nothing about a Go upgrade changes
// them, but this names the toolchain the package was verified with - the same one github_backup-go builds
// with - so that "green here" and "green there" mean the same build.
go 1.27.4

require golang.org/x/sys v0.51.0
