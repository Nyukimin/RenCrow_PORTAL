package main

import (
	"os"

	"github.com/Nyukimin/RenCrow_PORTAL/internal/buildinfo"
	"github.com/Nyukimin/RenCrow_PORTAL/internal/verify"
)

func main() {
	if buildInfoHandled, buildInfoExitCode := buildinfo.HandleBuildInfoFlag(os.Args[1:], os.Stdout, os.Stderr); buildInfoHandled {
		os.Exit(buildInfoExitCode)
	}

	os.Exit(verify.Main(os.Args[1:], os.Stdout, os.Stderr))
}
