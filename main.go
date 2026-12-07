package main

import (
	"flag"
	"log"

	"projecthub/internal/desktop"
)

var version = "dev"

func main() {
	headless := flag.Bool("headless", false, "run only the HTTP service without the desktop window")
	flag.Parse()

	if *headless {
		if err := runHeadless(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := desktop.Run(webAssets(), version); err != nil {
		log.Fatal(err)
	}
}
