package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/version"
)

// BundleUsage is the `gsd bundle` usage text.
const BundleUsage = `gsd bundle — build or read directly from the gsd-assets.zip content archive without unpacking

Usage:
  gsd bundle build [--source <dir>] [--output <zip-path>] [--json]
  gsd bundle list [--prefix <prefix>] [--gsd-home <path>] [--json]
  gsd bundle read <entry-path> [--gsd-home <path>]
  gsd bundle extract-file <entry-path> --output <dest-path> [--gsd-home <path>]
`

func runBundle(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, BundleUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "build":
		srcDir := "."
		outZip := bundle.DefaultBundleFilename
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--source", "-s":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --source")
					return 2
				}
				srcDir = rest[i]
			case "--output", "-o":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --output")
					return 2
				}
				outZip = rest[i]
			case "--json":
				emitJSON = true
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				writef(stderr, "Unknown flag for bundle build: %s\n", rest[i])
				return 2
			}
		}
		res, err := bundle.BuildZip(srcDir, outZip)
		if err != nil {
			writef(stderr, "Error building bundle: %v\n", err)
			return 1
		}
		if emitJSON {
			b, _ := json.MarshalIndent(res, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Built %s (%d files, %d bytes, sha256:%s)\n", res.OutputPath, res.FileCount, res.TotalBytes, res.SHA256)
		}
		return 0

	case "list":
		prefix := ""
		gsdHome := ""
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--prefix", "-p":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --prefix")
					return 2
				}
				prefix = rest[i]
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--json":
				emitJSON = true
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && prefix == "" {
					prefix = rest[i]
				} else {
					writef(stderr, "Unknown flag for bundle list: %s\n", rest[i])
					return 2
				}
			}
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		entries, err := b.List(prefix)
		if err != nil {
			writef(stderr, "Error listing bundle: %v\n", err)
			return 1
		}
		if emitJSON {
			payload := map[string]any{
				"source":  b.SourcePath(),
				"is_zip":  b.IsZip(),
				"prefix":  prefix,
				"count":   len(entries),
				"entries": entries,
			}
			enc, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(enc))
		} else {
			for _, e := range entries {
				writeln(stdout, e)
			}
		}
		return 0

	case "read":
		entryPath := ""
		gsdHome := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && entryPath == "" {
					entryPath = rest[i]
				} else {
					writef(stderr, "Unknown argument for bundle read: %s\n", rest[i])
					return 2
				}
			}
		}
		if entryPath == "" {
			writeln(stderr, "Missing <entry-path> for bundle read")
			write(stderr, BundleUsage)
			return 2
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		raw, err := b.ReadFile(entryPath)
		if err != nil {
			writef(stderr, "Error reading %s from bundle: %v\n", entryPath, err)
			return 1
		}
		_, _ = stdout.Write(raw)
		return 0

	case "extract-file":
		entryPath := ""
		outPath := ""
		gsdHome := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--output", "-o":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --output")
					return 2
				}
				outPath = rest[i]
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && entryPath == "" {
					entryPath = rest[i]
				} else {
					writef(stderr, "Unknown argument for bundle extract-file: %s\n", rest[i])
					return 2
				}
			}
		}
		if entryPath == "" || outPath == "" {
			writeln(stderr, "bundle extract-file requires <entry-path> and --output <dest-path>")
			write(stderr, BundleUsage)
			return 2
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		raw, err := b.ReadFile(entryPath)
		if err != nil {
			writef(stderr, "Error reading %s from bundle: %v\n", entryPath, err)
			return 1
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			writef(stderr, "Error creating parent directory for %s: %v\n", outPath, err)
			return 1
		}
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			writef(stderr, "Error writing %s: %v\n", outPath, err)
			return 1
		}
		writef(stdout, "Extracted %s -> %s (%d bytes)\n", entryPath, outPath, len(raw))
		return 0

	default:
		writef(stderr, "Unknown bundle subcommand: %s\n", sub)
		write(stderr, BundleUsage)
		return 2
	}
}
