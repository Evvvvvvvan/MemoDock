package main

import (
	"fmt"
	"os"
	"strings"

	"memodock/desktop/backend"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == backend.PDFReaderFlag {
		os.Exit(backend.PDFReader())
	}
	if len(os.Args) == 2 && os.Args[1] == "--help" || len(os.Args) == 3 && os.Args[1] == "--project" && os.Args[2] == "--help" {
		if err := backend.ProjectCLI("", "", []string{"--help"}, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 3 || os.Args[1] != "--project" {
		fmt.Fprintln(os.Stderr, "memodock-web --project <absolute-directory|.> [--listen 127.0.0.1:43280] [--host name:port --cert file --key file]\nmemodock-web --project --help")
		os.Exit(2)
	}
	location, err := backend.OpenLocation()
	if err == nil {
		args := os.Args[2:]
		if len(args) == 1 || strings.HasPrefix(args[1], "-") {
			args = append([]string{args[0], "serve"}, args[1:]...)
		}
		err = backend.ProjectCLI(location.Directory, os.Args[0], args, os.Stdin, os.Stdout)
		location.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
