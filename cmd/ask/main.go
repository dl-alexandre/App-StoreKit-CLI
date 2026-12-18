package main

import (
	"os"

	"github.com/dl-alexandre/App-StoreKit-CLI/internal/cli"
	fleetcmd "github.com/dl-alexandre/App-StoreKit-CLI/internal/fleetcmd"
	cliver "github.com/dl-alexandre/cli-tools/version"
)

// Build-time variables (set by GoReleaser or build flags)
var (
	version   = "dev"
	gitCommit = "unknown"
	buildTime = "unknown"
)

func main() {
	(fleetcmd.Config{
		Name: "ask", Version: version, Repository: "dl-alexandre/App-StoreKit-CLI",
		Model:       func() any { return cli.DiscoveryModel() },
		Credentials: [][]string{{"ASK_ISSUER_ID", "ASK_KEY_ID", "ASK_BUNDLE_ID", "ASK_PRIVATE_KEY_PATH"}, {"ASK_ISSUER_ID", "ASK_KEY_ID", "ASK_BUNDLE_ID", "ASK_PRIVATE_KEY"}},
	}).Start()

	// Set version info in cli-tools
	cliver.Version = version
	cliver.GitCommit = gitCommit
	cliver.BuildTime = buildTime
	cliver.BinaryName = "ask"

	os.Exit(cli.Execute())
}
