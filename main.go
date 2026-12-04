package main

import (
	"context"
	"flag"
	"log"

	"github.com/Screenly/sbomify-terraform-provider/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

var version = "dev"

func main() {
	var isDebug bool
	flag.BoolVar(&isDebug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/screenly/sbomify",
		Debug:   isDebug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
