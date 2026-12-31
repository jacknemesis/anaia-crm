// buildweb compila web/src (TypeScript) a web/dist con esbuild, sin Node.
// Uso: go run ./tools/buildweb [-watch]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/evanw/esbuild/pkg/api"
)

func main() {
	watch := flag.Bool("watch", false, "recompilar al guardar")
	flag.Parse()
	opts := api.BuildOptions{
		EntryPoints:       []string{"web/src/main.ts", "web/src/styles.css"},
		Outdir:            "web/dist",
		Bundle:            true,
		MinifyWhitespace:  !*watch,
		MinifyIdentifiers: !*watch,
		MinifySyntax:      !*watch,
		Sourcemap:         api.SourceMapLinked,
		Target:            api.ES2020,
		Write:             true,
		LogLevel:          api.LogLevelInfo,
	}
	for _, f := range []string{"index.html", "manifest.webmanifest", "icon.svg", "logo.svg", "sw.js", "icon-180.png", "icon-192.png", "icon-512.png", "icon-mask.png"} {
		b, err := os.ReadFile(filepath.Join("web/public", f))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.WriteFile(filepath.Join("web/dist", f), b, 0o644)
	}
	if *watch {
		ctx, err := api.Context(opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ctx.Watch(api.WatchOptions{})
		select {}
	}
	if r := api.Build(opts); len(r.Errors) > 0 {
		os.Exit(1)
	}
}
