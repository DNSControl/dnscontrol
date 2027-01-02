package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/DNSControl/dnscontrol/v5/commands"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes/rdata"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/providers/_all"
	"github.com/DNSControl/dnscontrol/v5/pkg/version"
	"github.com/fatih/color"
)

//go:generate go run build/generate/generate.go build/generate/featureMatrix.go build/generate/functionTypes.go build/generate/dtsFile.go build/generate/ownersFile.go build/generate/labelerFile.go build/generate/readmeTable.go build/generate/outputPresets.go
//go:generate go run ./build/integrationprofiles

func main() {
	if os.Getenv("CI") == "true" {
		color.NoColor = false
	}
	if info, ok := debug.ReadBuildInfo(); !ok && info == nil {
		fmt.Fprint(os.Stderr, "Warning: dnscontrol was built without Go modules. See https://docs.dnscontrol.org/getting-started/getting-started#source for more information on how to build dnscontrol correctly.\n\n")
	}
	os.Exit(commands.Run("DNSControl version " + version.Version()))
}
