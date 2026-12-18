package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

func main() {
	log.SetFlags(0)
	index := flag.String("index", "", "write a new repository index from ZIP packages")
	inspect := flag.Bool("inspect", false, "inspect an existing ZIP instead of creating one")
	mode := flag.String("mode", "restricted", "requested mode: restricted or native")
	publisher := flag.String("publisher", "", "optional unverified publisher name")
	port := flag.Uint("udp", 0, "request a restricted loopback UDP port (1-65535)")
	flag.Parse()
	var result pluginpackage.Preview
	var err error
	switch {
	case *index != "" && flag.NFlag() == 1 && flag.NArg() > 0:
		if err = pluginpackage.WriteIndex(*index, flag.Args()); err != nil {
			log.Fatal(err)
		}
		return
	case *inspect && flag.NArg() == 1 && flag.NFlag() == 1:
		result, err = pluginpackage.Inspect(flag.Arg(0))
	case *index == "" && !*inspect && flag.NArg() == 2 && *port <= 65535:
		result, err = pluginpackage.Pack(flag.Arg(0), flag.Arg(1), pluginpackage.Metadata{Mode: *mode, Publisher: *publisher, UDPPort: uint16(*port)})
	default:
		log.Fatal("usage: pluginpack [flags] source-dir new.zip | pluginpack -inspect package.zip | pluginpack -index new.json package.zip [...]")
	}
	if err != nil {
		log.Fatal(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		log.Fatal(err)
	}
}
