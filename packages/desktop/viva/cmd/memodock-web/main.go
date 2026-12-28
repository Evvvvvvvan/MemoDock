package main

import (
	"fmt"
	"os"

	"memodock/desktop/backend"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == backend.PDFReaderFlag {
		os.Exit(backend.PDFReader())
	}
	if len(os.Args) < 3 || os.Args[1] != "--project" {
		fmt.Fprintln(os.Stderr, "memodock-web --project <absolute-directory|.> [--listen 127.0.0.1:43280] [--host name:port --cert file --key file]")
		os.Exit(2)
	}
	location, err := backend.OpenLocation()
	if err == nil {
		err = backend.ServeProject(location.Directory, os.Args[2], os.Args[3:], os.Stdout)
		location.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
