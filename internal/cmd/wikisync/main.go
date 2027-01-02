// Command wikisync validates docs links and generates or publishes GitHub Wiki pages from docs/.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const usage = `usage: wikisync [-root dir] [-manifest path] [-out dir] [-check | -dry-run | -push] [-remote url] [-message msg]

With no mode flag, -check is run.`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("wikisync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	manifestPath := fs.String("manifest", "docs/wiki-manifest.json", "path to wiki manifest JSON")
	outDir := fs.String("out", "", "output directory for generated wiki pages")
	checkMode := fs.Bool("check", false, "validate manifest, sources, unmapped guides, links, and anchors")
	dryRun := fs.Bool("dry-run", false, "generate pages and print files and link rewrites without pushing")
	pushMode := fs.Bool("push", false, "generate pages and push changes to the .wiki.git remote")
	remote := fs.String("remote", "", "target .wiki.git remote URL or path (defaults to manifest wiki_remote)")
	commitMsg := fs.String("message", "Sync wiki from docs", "commit message for -push")
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dryRun && *pushMode {
		fmt.Fprintln(stderr, "wikisync: -dry-run and -push cannot be combined")
		return 2
	}
	if !*checkMode && !*dryRun && !*pushMode {
		*checkMode = true
	}

	absRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(stderr, "wikisync:", err)
		return 2
	}
	mPath := *manifestPath
	if !filepath.IsAbs(mPath) {
		mPath = filepath.Join(absRoot, filepath.FromSlash(mPath))
	}

	m, err := loadManifest(mPath)
	if err != nil {
		fmt.Fprintln(stderr, "wikisync:", err)
		return 2
	}

	res, err := buildWiki(absRoot, m)
	if err != nil {
		fmt.Fprintln(stderr, "wikisync:", err)
		return 2
	}
	if len(res.Problems) > 0 {
		for _, p := range res.Problems {
			fmt.Fprintln(stderr, p.String())
		}
		return 1
	}

	if *outDir != "" {
		absOut, err := filepath.Abs(*outDir)
		if err != nil {
			fmt.Fprintln(stderr, "wikisync:", err)
			return 2
		}
		if err := writeFiles(absOut, res.Files); err != nil {
			fmt.Fprintln(stderr, "wikisync:", err)
			return 1
		}
	}

	if *dryRun {
		fmt.Fprintf(stdout, "Generated %d wiki files:\n", len(res.Files))
		for _, f := range res.Files {
			fmt.Fprintf(stdout, "  %s (%d bytes)\n", f.Name, len(f.Content))
		}
		fmt.Fprintf(stdout, "Link rewrites (%d):\n", len(res.Rewrites))
		for _, rw := range res.Rewrites {
			fmt.Fprintf(stdout, "  %s:%d -> %s: %s => %s\n", rw.Source, rw.Line, rw.Output, rw.Original, rw.Rewritten)
		}
		return 0
	}

	if *pushMode {
		targetRemote := *remote
		if targetRemote == "" {
			targetRemote = m.WikiRemote
		}
		if targetRemote == "" {
			fmt.Fprintln(stderr, "wikisync: no remote specified and manifest wiki_remote is empty")
			return 2
		}
		pushed, err := pushWiki(targetRemote, *commitMsg, res.Files)
		if err != nil {
			fmt.Fprintln(stderr, "wikisync:", err)
			return 1
		}
		if !pushed {
			fmt.Fprintln(stdout, "wikisync: no changes to push")
			return 0
		}
		fmt.Fprintf(stdout, "wikisync: pushed %d wiki files to %s\n", len(res.Files), targetRemote)
		return 0
	}

	fmt.Fprintf(stdout, "wikisync: ok (%d pages checked, %d rewrites)\n", len(m.Pages), len(res.Rewrites))
	return 0
}
