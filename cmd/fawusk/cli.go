package main

// Command-line interface for Fawusk: pack, unpack, list, verify, repair.
// Dispatched from main() before any GUI or local web server starts, so the
// same binary works as a windowed app and as a CLI tool on Windows and Linux.
//
// Exit codes: 0 success, 1 operation error, 2 bad usage.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"engine/v2"
	"engine/v2/facade"
	"engine/v2/faw5"
)

const (
	cliExitOK    = 0
	cliExitError = 1
	cliExitUsage = 2

	cliPasswordEnv       = "FAWUSK_PASSWORD"
	cliOutputPasswordEnv = "FAWUSK_OUTPUT_PASSWORD"
)

// cliInvoked reports whether args start with a CLI command or built-in flag.
// Everything else (no arguments, --no-browser, --port, --scan-customav,
// --decrypt-report, a file path) keeps the normal GUI / web startup.
func cliInvoked(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "pack", "unpack", "list", "verify", "repair", "update", "convert", "help", "version", "--help", "-h", "--version":
		return true
	}
	return false
}

// ---- argument parsing ----

type cliFlag struct {
	name     string
	short    string
	hasValue bool
	repeat   bool
}

type cliParsed struct {
	values map[string][]string
	bools  map[string]bool
	pos    []string
}

func (p *cliParsed) has(name string) bool {
	if _, ok := p.values[name]; ok {
		return true
	}
	return p.bools[name]
}

func (p *cliParsed) value(name string) string {
	v := p.values[name]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// parseCLIFlags accepts "--flag value", "--flag=value", "-f value", "-f=value"
// and "--" as the end-of-options marker. -h/--help is always recognized.
func parseCLIFlags(args []string, specs []cliFlag) (*cliParsed, error) {
	p := &cliParsed{values: map[string][]string{}, bools: map[string]bool{}}
	long := map[string]cliFlag{}
	short := map[string]cliFlag{}
	for _, s := range specs {
		long[s.name] = s
		if s.short != "" {
			short[s.short] = s
		}
	}
	help := cliFlag{name: "help", short: "h"}
	long["help"] = help
	short["h"] = help

	assign := func(f cliFlag, val string, hasVal bool) error {
		if f.hasValue {
			if !hasVal {
				return fmt.Errorf("option --%s requires a value", f.name)
			}
			if !f.repeat && len(p.values[f.name]) > 0 {
				return fmt.Errorf("option --%s given more than once", f.name)
			}
			p.values[f.name] = append(p.values[f.name], val)
			return nil
		}
		if hasVal {
			return fmt.Errorf("option --%s does not take a value", f.name)
		}
		p.bools[f.name] = true
		return nil
	}

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			p.pos = append(p.pos, a)
			continue
		}
		var f cliFlag
		var ok bool
		var val string
		var hasVal bool
		if strings.HasPrefix(a, "--") {
			name := a[2:]
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				val, hasVal = name[eq+1:], true
				name = name[:eq]
			}
			f, ok = long[name]
			if !ok {
				return nil, fmt.Errorf("unknown option --%s", name)
			}
		} else {
			name := strings.TrimPrefix(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				val, hasVal = name[eq+1:], true
				name = name[:eq]
			}
			f, ok = short[name]
			if !ok {
				return nil, fmt.Errorf("unknown option %s", a)
			}
		}
		if f.hasValue && !hasVal {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("option --%s requires a value", f.name)
			}
			i++
			val = args[i]
			hasVal = true
		}
		if err := assign(f, val, hasVal); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// ---- shared helpers ----

func cliUsageErrorf(stderr io.Writer, cmd, msg string) int {
	fmt.Fprintf(stderr, "fawusk %s: %s\n", cmd, msg)
	fmt.Fprintf(stderr, "Run 'fawusk %s --help' for usage.\n", cmd)
	return cliExitUsage
}

func cliOpErrorf(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "fawusk: "+format+"\n", args...)
	return cliExitError
}

// cliResolvePassword returns --password when given, otherwise FAWUSK_PASSWORD.
// The password itself is never printed or logged.
func cliResolvePassword(p *cliParsed) (string, error) {
	if p.has("password") {
		pw := p.value("password")
		if pw == "" {
			return "", errors.New("--password requires a non-empty value")
		}
		return pw, nil
	}
	return os.Getenv(cliPasswordEnv), nil
}

// cliResolveOutputPassword returns --output-password when given, otherwise
// FAWUSK_OUTPUT_PASSWORD. The password is never printed or logged.
func cliResolveOutputPassword(p *cliParsed) string {
	if p.has("output-password") {
		return p.value("output-password")
	}
	return os.Getenv(cliOutputPasswordEnv)
}

// cliArchiveError turns FAW 4/5 password errors into clear CLI messages while
// leaving all other errors untouched.
func cliArchiveError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errArchivePasswordRequired) {
		return errors.New("archive is encrypted: pass --password or set FAWUSK_PASSWORD")
	}
	if errors.Is(err, errWrongArchivePassword) {
		return errors.New("wrong password or damaged encrypted archive")
	}
	return err
}

// cliResolveArchivePath checks that the archive (or the first volume of a
// FAW 4 volume set) is a regular file and returns its absolute logical path.
func cliResolveArchivePath(arg string) (string, error) {
	if strings.TrimSpace(arg) == "" {
		return "", errors.New("empty archive path")
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", err
	}
	first := faw4FirstInputFile(abs)
	st, err := os.Lstat(first)
	if err != nil {
		return "", fmt.Errorf("archive %s: %w", arg, err)
	}
	if !st.Mode().IsRegular() || isLink(st) || platformUnsafe(first, st) {
		return "", fmt.Errorf("archive %s is not a regular file", arg)
	}
	return abs, nil
}

func cliFormatLabel(version int, path string) string {
	if version >= 1 && version <= 5 {
		return fmt.Sprintf("FAW %d", version)
	}
	if version == 0 {
		return "unknown"
	}
	name := archiveFormatName(path)
	if name == "zip" {
		return "ZIP"
	}
	return strings.ToUpper(name)
}

// cliDefaultUnpackName derives the destination folder name for an archive:
// the archive base name without volume suffix (.001) and extension.
func cliDefaultUnpackName(base string) string {
	name := base
	if b, idx, ok := faw4VolumeSuffix(name); ok && idx >= 1 {
		name = b
	}
	if ext := filepath.Ext(name); ext != "" && ext != name {
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "unpacked"
	}
	return name
}

func cliCountDir(root string) (files int, bytes int64) {
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, e := d.Info(); e == nil {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes
}

func cliCountWriter(n *uint64) io.WriteCloser {
	return &cliCounter{n: n}
}

type cliCounter struct{ n *uint64 }

func (c *cliCounter) Write(b []byte) (int, error) {
	*c.n += uint64(len(b))
	return len(b), nil
}
func (c *cliCounter) Close() error { return nil }

// ---- top-level dispatch ----

func runCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printCLIUsage(stderr)
		return cliExitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "--help", "-h":
		return runCLIHelp(rest, stdout, stderr)
	case "version", "--version":
		if len(rest) != 0 {
			return cliUsageErrorf(stderr, "version", "version takes no arguments")
		}
		fmt.Fprintf(stdout, "Fawusk %s (engine %s; %s/%s)\n", appVersion, engine.Version, runtime.GOOS, runtime.GOARCH)
		return cliExitOK
	case "pack":
		return runCLIPack(rest, stdout, stderr)
	case "unpack":
		return runCLIUnpack(rest, stdout, stderr)
	case "list":
		return runCLIList(rest, stdout, stderr)
	case "verify":
		return runCLIVerify(rest, stdout, stderr)
	case "repair":
		return runCLIRepair(rest, stdout, stderr)
	case "update":
		return runCLIUpdate(rest, stdout, stderr)
	case "convert":
		return runCLIConvert(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "fawusk: unknown command %q\n", cmd)
		printCLIUsage(stderr)
		return cliExitUsage
	}
}

func runCLIHelp(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printCLIUsage(stdout)
		return cliExitOK
	}
	if len(args) > 1 {
		return cliUsageErrorf(stderr, "help", "expected at most one command name")
	}
	switch args[0] {
	case "pack":
		printCLIPackHelp(stdout)
	case "unpack":
		printCLIUnpackHelp(stdout)
	case "list":
		printCLIListHelp(stdout)
	case "verify":
		printCLIVerifyHelp(stdout)
	case "repair":
		printCLIRepairHelp(stdout)
	case "update":
		printCLIUpdateHelp(stdout)
	case "convert":
		printCLIConvertHelp(stdout)
	case "help", "version":
		printCLIUsage(stdout)
	default:
		return cliUsageErrorf(stderr, "help", fmt.Sprintf("unknown command %q", args[0]))
	}
	return cliExitOK
}

// ---- pack ----

func runCLIPack(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{
		{name: "output", short: "o", hasValue: true},
		{name: "format", hasValue: true},
		{name: "level", hasValue: true},
		{name: "codec", hasValue: true},
		{name: "password", hasValue: true},
		{name: "recovery", hasValue: true},
		{name: "volume-mb", hasValue: true},
		{name: "skip-scan"},
		{name: "quiet", short: "q"},
	}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "pack", err.Error())
	}
	if p.bools["help"] {
		printCLIPackHelp(stdout)
		return cliExitOK
	}
	usage := func(msg string) int { return cliUsageErrorf(stderr, "pack", msg) }
	if !p.has("output") {
		return usage("missing required option -o/--output <archive.faw>")
	}
	out := p.value("output")
	if out == "" || strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return usage("--output requires a file path")
	}
	if len(p.pos) == 0 {
		return usage("no input files or folders given")
	}

	format := "faw4"
	if p.has("format") {
		switch strings.ToLower(strings.TrimSpace(p.value("format"))) {
		case "faw5":
			format = "faw5"
		case "faw4", "faw":
			format = "faw4"
		case "faw3":
			format = "faw3"
		case "faw2":
			format = "faw2"
		case "faw1":
			format = "faw1"
		case "zip":
			format = "zip"
		default:
			return usage(fmt.Sprintf("unsupported --format %q (use faw5, faw4, faw3, faw2, faw1 or zip)", p.value("format")))
		}
	}

	level := 6
	if p.has("level") {
		n, e := strconv.Atoi(strings.TrimSpace(p.value("level")))
		if e != nil || (n != 1 && n != 6 && n != 9) {
			return usage(fmt.Sprintf("invalid --level %q (use 1, 6 or 9)", p.value("level")))
		}
		level = n
	}

	codec := ""
	if p.has("codec") {
		val := strings.ToLower(strings.TrimSpace(p.value("codec")))
		if format == "faw5" {
			switch val {
			case "auto", "fe1", "zstd", "store":
				codec = val
			default:
				return usage(fmt.Sprintf("invalid FAW 5 --codec %q (use auto, fe1, zstd or store)", p.value("codec")))
			}
		} else {
			switch val {
			case "auto", "zstd", "lzma2":
				codec = val
			default:
				return usage(fmt.Sprintf("invalid --codec %q (use auto, zstd or lzma2)", p.value("codec")))
			}
		}
	}

	recovery := 0
	if p.has("recovery") {
		n, e := strconv.Atoi(strings.TrimSpace(p.value("recovery")))
		if e != nil || n < 0 || n > 5 {
			return usage(fmt.Sprintf("invalid --recovery %q (use 0..5)", p.value("recovery")))
		}
		recovery = n
	}

	volumeMB := 0
	if p.has("volume-mb") {
		n, e := strconv.Atoi(strings.TrimSpace(p.value("volume-mb")))
		if e != nil || n < 0 || n > 1<<20 {
			return usage(fmt.Sprintf("invalid --volume-mb %q (use 0..1048576)", p.value("volume-mb")))
		}
		volumeMB = n
	}

	if format != "faw4" && format != "faw5" {
		if p.has("password") {
			return usage("--password is supported only for FAW 4 and FAW 5")
		}
		if p.has("codec") {
			return usage("--codec is supported only for FAW 4 and FAW 5")
		}
		if recovery > 0 {
			return usage("--recovery is supported only for FAW 4 and FAW 5")
		}
		if volumeMB > 0 {
			return usage("--volume-mb is supported only for FAW 4 and FAW 5")
		}
	}

	password, err := cliResolvePassword(p)
	if err != nil {
		return usage(err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return usage("password is too long")
	}
	if format == "faw4" && codec == "" {
		// Same default as the FAW 4 packer: fast zstd on levels 1-4,
		// automatic zstd/lzma2 choice on levels 5-9.
		if level <= 4 {
			codec = "zstd"
		} else {
			codec = "auto"
		}
	}

	ext := ".faw"
	if format == "zip" {
		ext = ".zip"
	}
	if filepath.Ext(out) == "" {
		out += ext
	}
	if !strings.EqualFold(filepath.Ext(out), ext) {
		return usage(fmt.Sprintf("output path must end with %s for format %s", ext, format))
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	inputs := make([]string, 0, len(p.pos))
	for _, in := range p.pos {
		abs, e := filepath.Abs(in)
		if e != nil {
			return cliOpErrorf(stderr, "%v", e)
		}
		if _, e = os.Lstat(abs); e != nil {
			return cliOpErrorf(stderr, "input %s: %v", in, e)
		}
		inputs = append(inputs, abs)
	}

	ctx := context.Background()
	baseFormat := format
	if format == "faw4" {
		token := "faw4"
		switch codec {
		case "zstd":
			token = "faw4-zstd"
		case "lzma2":
			token = "faw4-lzma2"
		}
		ctx = withPackFormat(ctx, token, password, recovery, volumeMB)
		baseFormat, _ = faw4FormatToken(token)
	}
	if format == "faw5" {
		ctx = withPackFormat(ctx, "faw5", password, recovery, volumeMB)
		if codec != "" {
			ctx = withFAW5Codec(ctx, codec)
		}
	}

	skipScan := p.bools["skip-scan"]
	quiet := p.bools["quiet"]
	av, err := packWithScanChoice(ctx, inputs, outAbs, baseFormat, level, !skipScan, nil)
	if err != nil {
		fmt.Fprintf(stderr, "fawusk: pack failed: %v\n", err)
		if av != nil && av.Engine != "" && !av.permitted() {
			fmt.Fprintf(stderr, "fawusk: CustomAV verdict: %s. Re-run with --skip-scan to pack without scanning at your own risk.\n", av.Verdict)
		}
		return cliExitError
	}
	if !quiet {
		if volumeMB > 0 {
			vols, _ := filepath.Glob(outAbs + ".[0-9][0-9][0-9]*")
			if len(vols) == 1 {
				fmt.Fprintf(stdout, "Created: %s (1 volume)\n", vols[0])
			} else if len(vols) > 1 {
				fmt.Fprintf(stdout, "Created: %s .. %s (%d volumes)\n", vols[0], vols[len(vols)-1], len(vols))
			} else {
				fmt.Fprintf(stdout, "Created volume set: %s.001\n", outAbs)
			}
		} else {
			fmt.Fprintf(stdout, "Created: %s\n", outAbs)
		}
		if format == "faw5" {
			if st, se := faw5ArchiveStats(withFAW5Password(context.Background(), password), outAbs); se == nil {
				fmt.Fprintf(stdout, "FAW 5: %d files, %d dirs; raw %d bytes, unique %d bytes, stored %d bytes, dedup saved %d bytes\n",
					st.Files, st.Dirs, st.RawBytes, st.UniqueBytes, st.StoredBytes, st.DedupSaved)
			}
		}
	}
	return cliExitOK
}

// ---- unpack ----

func runCLIUnpack(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{
		{name: "dest", short: "d", hasValue: true},
		{name: "password", hasValue: true},
		{name: "selected", hasValue: true, repeat: true},
		{name: "max-files", hasValue: true},
		{name: "max-total-mb", hasValue: true},
		{name: "max-entry-mb", hasValue: true},
		{name: "max-depth", hasValue: true},
		{name: "yes"},
		{name: "quiet", short: "q"},
	}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "unpack", err.Error())
	}
	if p.bools["help"] {
		printCLIUnpackHelp(stdout)
		return cliExitOK
	}
	usage := func(msg string) int { return cliUsageErrorf(stderr, "unpack", msg) }
	if p.has("dest") && p.value("dest") == "" {
		return usage("--dest requires a non-empty directory path")
	}
	if len(p.pos) != 1 {
		return usage("exactly one archive path is required")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return usage(err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return usage("password is too long")
	}

	var selected []string
	seenSel := map[string]bool{}
	for _, raw := range p.values["selected"] {
		for _, part := range strings.Split(raw, ",") {
			name := strings.TrimSpace(part)
			name = strings.TrimSuffix(name, "/")
			if name == "" || seenSel[name] {
				continue
			}
			seenSel[name] = true
			selected = append(selected, name)
		}
	}
	if p.has("selected") && len(selected) == 0 {
		return usage("--selected requires at least one entry name")
	}

	abs, err := cliResolveArchivePath(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	version, err := archiveVersion(abs)
	if err != nil {
		return cliOpErrorf(stderr, "%v", cliArchiveError(err))
	}
	if version == 0 {
		return cliOpErrorf(stderr, "not a supported archive: %s", p.pos[0])
	}

	var destAbs string
	if p.has("dest") {
		destAbs, err = filepath.Abs(p.value("dest"))
		if err != nil {
			return cliOpErrorf(stderr, "%v", err)
		}
	} else {
		destAbs, err = filepath.Abs(cliDefaultUnpackName(filepath.Base(abs)))
		if err != nil {
			return cliOpErrorf(stderr, "%v", err)
		}
	}
	if _, e := os.Lstat(destAbs); e == nil {
		return cliOpErrorf(stderr, "destination already exists: %s", destAbs)
	} else if !os.IsNotExist(e) {
		return cliOpErrorf(stderr, "%v", e)
	}
	if st, e := os.Stat(filepath.Dir(destAbs)); e != nil || !st.IsDir() {
		return cliOpErrorf(stderr, "destination parent directory is unavailable: %s", filepath.Dir(destAbs))
	}

	limits, err := cliParseExtractLimits(p)
	if err != nil {
		return usage(err.Error())
	}
	if !limits.isDefault() && version >= 1 && version <= 4 {
		return cliOpErrorf(stderr, "custom extraction limits are supported for FAW 5, ZIP and external archives")
	}
	ctx := withExtractLimits(withFAW4Options(context.Background(), faw4Options{Password: password}), limits)
	// Read the catalogue first: this validates the password and gives
	// directory flags for --selected before any content is decoded.
	entries, err := scanArchive(ctx, abs, nil)
	if err != nil {
		return cliOpErrorf(stderr, "%v", cliArchiveError(err))
	}
	var choices []extractionChoice
	if len(selected) > 0 {
		known := make(map[string]bool, len(entries))
		for _, a := range entries {
			known[a.Name] = a.Directory
		}
		for _, name := range selected {
			dir, ok := known[name]
			if !ok {
				return cliOpErrorf(stderr, "entry not found in archive: %s", name)
			}
			choices = append(choices, extractionChoice{Name: name, Directory: dir})
		}
	}

	unpackWith := func(consent *avConsent) (avResult, error) {
		if len(choices) > 0 {
			return secureUnpackSelected(ctx, abs, destAbs, choices, consent, nil)
		}
		if consent != nil {
			return secureUnpackWithConsent(ctx, abs, destAbs, *consent, nil)
		}
		return secureUnpack(ctx, abs, destAbs, nil)
	}

	var res avResult
	if p.bools["yes"] {
		// --yes mirrors the GUI risk consent: only after a complete scan of
		// an intact archive (all entries) may the user take the risk.
		scan := scanSecurity(ctx, abs, nil)
		if scan.permitted() {
			res, err = unpackWith(nil)
		} else if scan.overridePossible() && scan.ScanScope == "all_entries" {
			c := riskConsent(scan)
			if c.Authorized {
				res, err = unpackWith(&c)
			} else {
				err = fmt.Errorf("CustomAV: %s", scan.label())
			}
		} else {
			err = fmt.Errorf("CustomAV: %s", scan.label())
		}
	} else {
		res, err = unpackWith(nil)
	}
	if err != nil {
		fmt.Fprintf(stderr, "fawusk: unpack failed: %v\n", cliArchiveError(err))
		return cliExitError
	}
	_ = res
	if !p.bools["quiet"] {
		files, bytes := cliCountDir(destAbs)
		fmt.Fprintf(stdout, "Extracted %d files (%d bytes) to %s\n", files, bytes, destAbs)
	}
	return cliExitOK
}

// ---- list ----

func runCLIList(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{{name: "password", hasValue: true}}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "list", err.Error())
	}
	if p.bools["help"] {
		printCLIListHelp(stdout)
		return cliExitOK
	}
	if len(p.pos) != 1 {
		return cliUsageErrorf(stderr, "list", "exactly one archive path is required")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return cliUsageErrorf(stderr, "list", err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return cliUsageErrorf(stderr, "list", "password is too long")
	}
	abs, err := cliResolveArchivePath(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	version, err := archiveVersion(abs)
	if err != nil {
		return cliOpErrorf(stderr, "%v", cliArchiveError(err))
	}
	if version == 0 {
		return cliOpErrorf(stderr, "not a supported archive: %s", p.pos[0])
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Password: password})
	entries, err := scanArchive(ctx, abs, nil)
	if err != nil {
		return cliOpErrorf(stderr, "%v", cliArchiveError(err))
	}
	for _, a := range entries {
		kind := "-"
		if a.Directory {
			kind = "d"
		} else if a.Symlink {
			kind = "l"
		}
		mode := "----"
		if a.Mode != 0 {
			mode = fmt.Sprintf("%04o", a.Mode&07777)
		}
		name := a.Name
		if a.Directory {
			name += "/"
		}
		if a.Symlink && a.Link != "" {
			name += " -> " + a.Link
		}
		fmt.Fprintf(stdout, "%s %s %12d %s\n", kind, mode, a.Size, name)
	}
	return cliExitOK
}

// ---- verify ----

type cliVerifyResult struct {
	Format     string
	Version    int
	Entries    int
	Files      int
	TotalBytes uint64
}

// cliVerifyArchive decodes the whole archive through the existing checked
// readers. For FAW 1-4 this validates headers, catalogue hashes/checksums,
// block checksums and per-file SHA-256; for external formats it decodes every
// entry and checks stream CRC/size where the format provides them.
func cliVerifyArchive(ctx context.Context, abs string, progress report) (cliVerifyResult, error) {
	var res cliVerifyResult
	version, err := archiveVersion(abs)
	if err != nil {
		return res, err
	}
	res.Version = version
	switch {
	case version == 5:
		res.Format = cliFormatLabel(version, abs)
		entries, err := scanArchive(ctx, abs, nil)
		if err != nil {
			return res, err
		}
		res.Entries = len(entries)
		before, beforeSize, err := hashArchive(ctx, abs)
		if err != nil {
			return res, err
		}
		files, total, err := verifyFAW5(ctx, abs, progress)
		if err != nil {
			return res, err
		}
		res.Files = files
		res.TotalBytes = total
		after, afterSize, err := hashArchive(ctx, abs)
		if err != nil {
			return res, err
		}
		if before != after || beforeSize != afterSize {
			return res, errors.New("archive changed during verification")
		}
		return res, nil
	case version >= 1 && version <= 4:
		res.Format = cliFormatLabel(version, abs)
		entries, err := scanArchive(ctx, abs, nil)
		if err != nil {
			return res, err
		}
		res.Entries = len(entries)
		before, beforeSize, err := hashArchive(ctx, abs)
		if err != nil {
			return res, err
		}
		reader, err := NewFawReader(abs)
		if err != nil {
			return res, err
		}
		err = reader.ReadAll(ctx, func(entry archiveEntry) (io.WriteCloser, error) {
			if !entry.Directory {
				res.Files++
			}
			return cliCountWriter(&res.TotalBytes), nil
		}, progress)
		if err != nil {
			return res, err
		}
		after, afterSize, err := hashArchive(ctx, abs)
		if err != nil {
			return res, err
		}
		if before != after || beforeSize != afterSize {
			if version == 4 {
				return res, errors.New("FAW 4 archive was damaged: the recovery record repaired it during verification; run verify again or repair explicitly")
			}
			return res, errors.New("archive changed during verification")
		}
		return res, nil
	case version == archiveZIP || supportedExternal(version):
		res.Format = cliFormatLabel(version, abs)
		entries, err := scanArchive(ctx, abs, nil)
		if err != nil {
			return res, err
		}
		res.Entries = len(entries)
		vctx := context.WithValue(ctx, avContextKey{}, (*avRun)(nil))
		vctx = context.WithValue(vctx, entryStreamFactoryKey{}, entryStreamFactory(func(name string) (io.WriteCloser, error) {
			res.Files++
			return cliCountWriter(&res.TotalBytes), nil
		}))
		if err := unpack(vctx, abs, "", progress); err != nil {
			return res, err
		}
		return res, nil
	default:
		return res, errors.New("not a supported archive")
	}
}

func runCLIVerify(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{{name: "password", hasValue: true}}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "verify", err.Error())
	}
	if p.bools["help"] {
		printCLIVerifyHelp(stdout)
		return cliExitOK
	}
	if len(p.pos) != 1 {
		return cliUsageErrorf(stderr, "verify", "exactly one archive path is required")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return cliUsageErrorf(stderr, "verify", err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return cliUsageErrorf(stderr, "verify", "password is too long")
	}
	abs, err := cliResolveArchivePath(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Password: password})
	res, err := cliVerifyArchive(ctx, abs, nil)
	if err != nil {
		fmt.Fprintf(stderr, "fawusk: verify failed: %v\n", cliArchiveError(err))
		return cliExitError
	}
	fmt.Fprintf(stdout, "OK: %s (%s, %d entries, %d files, %d bytes verified)\n", abs, res.Format, res.Entries, res.Files, res.TotalBytes)
	return cliExitOK
}

// ---- repair ----

func runCLIRepair(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{{name: "password", hasValue: true}}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "repair", err.Error())
	}
	if p.bools["help"] {
		printCLIRepairHelp(stdout)
		return cliExitOK
	}
	if len(p.pos) != 1 {
		return cliUsageErrorf(stderr, "repair", "exactly one archive path is required")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return cliUsageErrorf(stderr, "repair", err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return cliUsageErrorf(stderr, "repair", "password is too long")
	}
	abs, err := cliResolveArchivePath(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	version, err := archiveVersion(abs)
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	if version == 5 {
		st, rerr := faw5.RecoverFile(abs, faw5.OpenOptions{Password: []byte(password)})
		if errors.Is(rerr, faw5.ErrNoRecovery) {
			return cliOpErrorf(stderr, "FAW 5 archive has no recovery records; cannot repair")
		}
		if rerr != nil {
			fmt.Fprintf(stderr, "fawusk: repair failed: %v\n", cliArchiveError(faw5Error(rerr)))
			return cliExitError
		}
		if st.RepairedChunks == 0 && !st.MetadataRecovered {
			fmt.Fprintf(stdout, "Archive is intact; no repair needed: %s\n", abs)
		} else {
			fmt.Fprintf(stdout, "Repaired: %s (%d chunks, %d bytes, %d parity blocks restored)\n", abs, st.RepairedChunks, st.RepairedBytes, st.ParityBlocksUsed)
		}
		return cliExitOK
	}
	if version != 4 {
		return cliOpErrorf(stderr, "repair is supported only for FAW 4 and FAW 5 archives (detected: %s)", cliFormatLabel(version, abs))
	}
	written, err := faw4RepairArchive(context.Background(), abs)
	if err != nil {
		if errors.Is(err, errFAW4NoRecovery) {
			return cliOpErrorf(stderr, "FAW 4 archive has no recovery record; cannot repair")
		}
		fmt.Fprintf(stderr, "fawusk: repair failed: %v\n", err)
		return cliExitError
	}
	if written == 0 {
		fmt.Fprintf(stdout, "Archive is intact; no repair needed: %s\n", abs)
	} else {
		fmt.Fprintf(stdout, "Repaired: %s (%d recovery slices restored)\n", abs, written)
	}
	return cliExitOK
}

// ---- help text ----

func cliParseExtractLimits(p *cliParsed) (extractLimits, error) {
	lim := defaultExtractLimits()
	parseInt := func(name string, min, max int) (int, bool, error) {
		if !p.has(name) {
			return 0, false, nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(p.value(name)))
		if err != nil || n < min || n > max {
			return 0, false, fmt.Errorf("--%s requires an integer from %d to %d", name, min, max)
		}
		return n, true, nil
	}
	if n, ok, err := parseInt("max-files", 1, 10000000); err != nil {
		return lim, err
	} else if ok {
		lim.MaxFiles = n
	}
	totalSet := false
	if n, ok, err := parseInt("max-total-mb", 1, 1048576); err != nil {
		return lim, err
	} else if ok {
		lim.MaxTotalBytes = uint64(n) << 20
		totalSet = true
	}
	entrySet := false
	if n, ok, err := parseInt("max-entry-mb", 1, 1048576); err != nil {
		return lim, err
	} else if ok {
		lim.MaxEntryBytes = uint64(n) << 20
		entrySet = true
	}
	if totalSet && !entrySet && lim.MaxEntryBytes > lim.MaxTotalBytes {
		lim.MaxEntryBytes = lim.MaxTotalBytes
	}
	if n, ok, err := parseInt("max-depth", 1, 1024); err != nil {
		return lim, err
	} else if ok {
		lim.MaxDepth = n
	}
	if lim.MaxEntryBytes > lim.MaxTotalBytes {
		return lim, errors.New("--max-entry-mb cannot exceed --max-total-mb")
	}
	return lim.normalized(), nil
}

func cliParseFaw5Codec(s string) (faw5.Codec, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto":
		return faw5.CodecAuto, nil
	case "fe1":
		return faw5.CodecFE1, nil
	case "zstd":
		return faw5.CodecZstd, nil
	case "store":
		return faw5.CodecStore, nil
	}
	return 0, fmt.Errorf("unknown FAW 5 codec %q (use auto, fe1, zstd or store)", s)
}

func cliParseFaw5Level(level int) (faw5.Level, error) {
	switch level {
	case 1:
		return faw5.LevelFast, nil
	case 6:
		return faw5.LevelBalanced, nil
	case 9:
		return faw5.LevelBest, nil
	}
	return 0, fmt.Errorf("unsupported FAW 5 level %d (use 1, 6 or 9)", level)
}

func cliSplitPair(raw string) (string, string, bool) {
	i := strings.Index(raw, "=")
	if i < 0 {
		return strings.TrimSpace(raw), "", false
	}
	return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+1:]), true
}

func runCLIUpdate(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{
		{name: "password", hasValue: true},
		{name: "add", hasValue: true, repeat: true},
		{name: "replace", hasValue: true, repeat: true},
		{name: "delete", hasValue: true, repeat: true},
		{name: "rename", hasValue: true, repeat: true},
		{name: "codec", hasValue: true},
		{name: "level", hasValue: true},
		{name: "quiet", short: "q"},
	}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "update", err.Error())
	}
	if p.bools["help"] {
		printCLIUpdateHelp(stdout)
		return cliExitOK
	}
	usage := func(msg string) int { return cliUsageErrorf(stderr, "update", msg) }
	if len(p.pos) != 1 {
		return usage("exactly one FAW 5 archive path is required")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return usage(err.Error())
	}
	if len(password) > faw4MaxPasswordLen {
		return usage("password is too long")
	}
	var req faw5UpdateRequest
	for _, raw := range p.values["add"] {
		var path, source string
		hasEq := false
		if _, err := os.Lstat(raw); err == nil {
			source = raw
		} else {
			path, source, hasEq = cliSplitPair(raw)
			if hasEq {
				if path == "" || source == "" {
					return usage("--add expects <archive-path>=<source> or <source>")
				}
			} else {
				source = path
				path = ""
			}
		}
		absSource, e := filepath.Abs(source)
		if e != nil {
			return usage(e.Error())
		}
		req.Changes = append(req.Changes, faw5.Change{Kind: faw5.ChangeAdd, Path: path, Source: absSource})
	}
	for _, raw := range p.values["replace"] {
		path, source, hasEq := cliSplitPair(raw)
		if !hasEq || path == "" || source == "" {
			return usage("--replace expects <archive-path>=<source>")
		}
		absSource, e := filepath.Abs(source)
		if e != nil {
			return usage(e.Error())
		}
		req.Changes = append(req.Changes, faw5.Change{Kind: faw5.ChangeReplace, Path: path, Source: absSource})
	}
	for _, raw := range p.values["delete"] {
		if strings.TrimSpace(raw) == "" {
			return usage("--delete requires an archive path")
		}
		req.Changes = append(req.Changes, faw5.Change{Kind: faw5.ChangeDelete, Path: strings.TrimSpace(raw)})
	}
	for _, raw := range p.values["rename"] {
		from, to, hasEq := cliSplitPair(raw)
		if !hasEq || from == "" || to == "" {
			return usage("--rename expects <old-path>=<new-path>")
		}
		req.Changes = append(req.Changes, faw5.Change{Kind: faw5.ChangeRename, Path: from, NewName: to})
	}
	if len(req.Changes) == 0 {
		return usage("specify at least one of --add, --replace, --delete or --rename")
	}
	if p.has("codec") {
		c, e := cliParseFaw5Codec(p.value("codec"))
		if e != nil {
			return usage(e.Error())
		}
		req.Codec = &c
	}
	if p.has("level") {
		n, e := strconv.Atoi(strings.TrimSpace(p.value("level")))
		if e != nil {
			return usage("--level requires 1, 6 or 9")
		}
		l, e := cliParseFaw5Level(n)
		if e != nil {
			return usage(e.Error())
		}
		req.Level = &l
	}
	abs, err := cliResolveArchivePath(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	version, err := archiveVersion(abs)
	if err != nil {
		return cliOpErrorf(stderr, "%v", cliArchiveError(err))
	}
	if version != 5 {
		return cliOpErrorf(stderr, "update supports only FAW 5 archives")
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Password: password})
	stats, err := updateFAW5Archive(ctx, abs, req, nil)
	if err != nil {
		fmt.Fprintf(stderr, "fawusk: update failed: %v\n", cliArchiveError(faw5Error(err)))
		return cliExitError
	}
	if !p.bools["quiet"] {
		fmt.Fprintf(stdout, "Updated: %s\n", abs)
		fmt.Fprintf(stdout, "FAW 5: %d files, %d dirs; raw %d bytes, unique %d bytes, stored %d bytes, dedup saved %d bytes\n",
			stats.Files, stats.Dirs, stats.RawBytes, stats.UniqueBytes, stats.StoredBytes, stats.DedupSaved)
		fmt.Fprintf(stdout, "Chunks: reused %d, new %d, removed %d\n", stats.ReusedChunks, stats.NewChunks, stats.RemovedChunks)
	}
	return cliExitOK
}

func runCLIConvert(args []string, stdout, stderr io.Writer) int {
	specs := []cliFlag{
		{name: "to", hasValue: true},
		{name: "format", hasValue: true},
		{name: "password", hasValue: true},
		{name: "output-password", hasValue: true},
		{name: "overwrite"},
		{name: "codec", hasValue: true},
		{name: "level", hasValue: true},
		{name: "recovery", hasValue: true},
		{name: "volume-mb", hasValue: true},
		{name: "max-files", hasValue: true},
		{name: "max-total-mb", hasValue: true},
		{name: "max-entry-mb", hasValue: true},
		{name: "max-depth", hasValue: true},
		{name: "quiet", short: "q"},
	}
	p, err := parseCLIFlags(args, specs)
	if err != nil {
		return cliUsageErrorf(stderr, "convert", err.Error())
	}
	if p.bools["help"] {
		printCLIConvertHelp(stdout)
		return cliExitOK
	}
	usage := func(msg string) int { return cliUsageErrorf(stderr, "convert", msg) }
	if len(p.pos) != 2 {
		return usage("exactly source and destination archive paths are required")
	}
	if p.has("to") && p.has("format") {
		return usage("use either --to or --format, not both")
	}
	password, err := cliResolvePassword(p)
	if err != nil {
		return usage(err.Error())
	}
	outputPassword := cliResolveOutputPassword(p)
	if len(password) > faw4MaxPasswordLen || len(outputPassword) > faw4MaxPasswordLen {
		return usage("password is too long")
	}
	limits, err := cliParseExtractLimits(p)
	if err != nil {
		return usage(err.Error())
	}
	srcAbs, err := filepath.Abs(p.pos[0])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	dstAbs, err := filepath.Abs(p.pos[1])
	if err != nil {
		return cliOpErrorf(stderr, "%v", err)
	}
	if (p.has("to") && strings.TrimSpace(p.value("to")) == "") || (p.has("format") && strings.TrimSpace(p.value("format")) == "") {
		return usage("--to requires a format")
	}
	chosen := strings.TrimSpace(p.value("to"))
	if chosen == "" {
		chosen = strings.TrimSpace(p.value("format"))
	}
	target, err := normalizeConvertTarget(chosen, dstAbs)
	if err != nil {
		return usage(err.Error())
	}
	if p.has("output-password") && target != "faw4" && target != "faw5" {
		return usage("--output-password is supported only with --to faw4 or faw5")
	}
	opts := facade.ConvertOptions{
		Format:         target,
		Overwrite:      p.bools["overwrite"],
		Password:       []byte(password),
		OutputPassword: []byte(outputPassword),
	}
	if p.has("codec") {
		if target != "faw5" {
			return usage("--codec is supported only with --to faw5")
		}
		c, e := cliParseFaw5Codec(p.value("codec"))
		if e != nil {
			return usage(e.Error())
		}
		opts.Faw5.Codec = c
	}
	if p.has("level") {
		if target != "faw5" {
			return usage("--level is supported only with --to faw5")
		}
		n, e := strconv.Atoi(strings.TrimSpace(p.value("level")))
		if e != nil {
			return usage("--level requires 1, 6 or 9")
		}
		l, e := cliParseFaw5Level(n)
		if e != nil {
			return usage(e.Error())
		}
		opts.Faw5.Level = l
	}
	if p.has("recovery") {
		if target != "faw5" {
			return usage("--recovery is supported only with --to faw5")
		}
		n, e := strconv.Atoi(strings.TrimSpace(p.value("recovery")))
		if e != nil || n < 0 || n > 5 {
			return usage("--recovery requires an integer from 0 to 5")
		}
		opts.Faw5.RecoveryPercent = n
	}
	if p.has("volume-mb") {
		if target != "faw5" {
			return usage("--volume-mb is supported only with --to faw5")
		}
		n, e := strconv.Atoi(strings.TrimSpace(p.value("volume-mb")))
		if e != nil || n < 0 || n > 1048576 {
			return usage("--volume-mb requires an integer from 0 to 1048576")
		}
		if n > 0 {
			opts.Faw5.VolumeSize = uint64(n) << 20
		}
	}
	ctx := withExtractLimits(context.Background(), limits)
	stats, err := convertArchive(ctx, srcAbs, dstAbs, opts, nil)
	if err != nil {
		fmt.Fprintf(stderr, "fawusk: convert failed: %v\n", cliArchiveError(faw5Error(err)))
		return cliExitError
	}
	if !p.bools["quiet"] {
		fmt.Fprintf(stdout, "Converted: %s (%s) -> %s (%s)\n", srcAbs, stats.SourceFormat, dstAbs, stats.TargetFormat)
		fmt.Fprintf(stdout, "Files: %d, dirs: %d; raw %d bytes, output %d bytes\n",
			stats.Files, stats.Dirs, stats.RawBytes, stats.OutputBytes)
	}
	return cliExitOK
}

func printCLIUpdateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk update [options] <archive.faw>

Updates an existing FAW 5 archive without repacking unchanged files: their
chunks are reused and only new content, changed files and metadata are written.
The updated archive is validated by CustomAV before it replaces the original.

Options:
      --add <source>                 Add a file/folder using its base name
      --add <archive-path>=<source>  Add at an explicit archive path
      --replace <archive-path>=<source>  Replace an existing file
      --delete <archive-path>        Delete a file or folder
      --rename <old-path>=<new-path> Rename/move an entry
      --codec <name>                 Codec for new chunks: auto, fe1, zstd, store
      --level <1|6|9>                Level for new chunks (default: keep archive)
      --password <pw>                FAW 5 password (or env FAWUSK_PASSWORD)
      --quiet, -q                    Suppress normal output
  -h, --help                         Show this help

Options may be repeated. At least one change is required.
`)
}

func printCLIConvertHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk convert [options] <source> <destination>

Converts archives between ZIP, FAWARC, FAW 4 and FAW 5. If --to/--format is
omitted, the target format is chosen from the destination extension
(.zip, .fawarc, .faw5, .faw/.faw4).

Options:
      --to <fmt>                 Target: zip, fawarc, faw4, faw5 (--format also works)
      --password <pw>            Password of the source archive (FAW 4/5)
      --output-password <pw>     Password for the created FAW 5/FAW 4 archive
      --overwrite                Replace an existing destination file
      --codec <name>             Target FAW 5 codec: auto, fe1, zstd, store
      --level <1|6|9>            Target FAW 5 level (default 6)
      --recovery <0..5>          Target FAW 5 recovery percent (default 0)
      --volume-mb <N>            Target FAW 5 volume size in MiB (0 = one file)
      --max-files <N>            Extraction limit: maximum entries
      --max-total-mb <N>         Extraction limit: total uncompressed MiB
      --max-entry-mb <N>         Extraction limit: MiB per entry
      --max-depth <N>            Extraction limit: path depth (default 64)
      --quiet, -q                Suppress normal output
  -h, --help                     Show this help

The converted archive is checked by CustomAV before it is published.

Password safety: --password/--output-password are visible to other processes
and may stay in shell history; prefer FAWUSK_PASSWORD/FAWUSK_OUTPUT_PASSWORD.
`)
}

func printCLIUsage(w io.Writer) {
	fmt.Fprintf(w, `Fawusk %s - command-line interface

Usage:
  fawusk <command> [options] [arguments]

Commands:
  pack     Create an archive:    fawusk pack [options] <input...> -o <archive.faw>
  unpack   Extract an archive:   fawusk unpack [options] <archive> [-d <dir>]
  list     List entries:         fawusk list [options] <archive>
  verify   Check integrity:      fawusk verify [options] <archive>
  repair   Repair FAW 4/5:      fawusk repair [options] <archive>
  update   Edit a FAW 5 archive: fawusk update [options] <archive.faw>
  convert  Convert archives:     fawusk convert [options] <source> <destination>
  help     Show help:            fawusk help [command]

Options:
  -h, --help   Show this help or help for a command (fawusk pack --help)
  --version    Print Fawusk and engine versions

Passwords:
  Use the FAWUSK_PASSWORD environment variable. --password <pw> is visible in
  process listings and may be saved in shell history.

Exit codes:
  0  success
  1  operation error
  2  bad usage
`, appVersion)
}

func printCLIPackHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk pack [options] <input...> -o <archive.faw>

Creates an archive from files and/or folders. Each input keeps its own base
name inside the archive (like the GUI).

Options:
  -o, --output <path>    Output archive path (required; ".faw" is appended
                         when the path has no extension; format zip needs ".zip")
      --format <fmt>     faw4 (default), faw5, faw3, faw2, faw1, zip
      --level <1|6|9>    Compression level (default 6)
      --codec <name>     FAW 4: auto, zstd, lzma2 (default: zstd for levels
                         1-4, auto for levels 5-9)
                         FAW 5: auto, fe1, zstd, store (default auto)
      --password <pw>    FAW 4/5 password (or env FAWUSK_PASSWORD; flag wins)
      --recovery <0..5>  Recovery record percent for FAW 4/5 (default 0 = off)
      --volume-mb <N>    Volume size in MiB for FAW 4/5 (default 0 = off;
                         volumes are written as <archive>.001, <archive>.002, ...)
                         FAW 5 stores content-defined chunks with deduplication;
                         recovery records and multi-volume sets work with it too.
      --skip-scan        Do not scan the created archive with CustomAV
                         (at your own risk; by default a blocked archive is
                         removed and packing fails)
      --quiet, -q        Suppress normal output
  -h, --help             Show this help

Password safety: --password is visible to other processes and may stay in
shell history; prefer FAWUSK_PASSWORD.
`)
}

func printCLIUnpackHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk unpack [options] <archive> [-d <dest>]

Extracts FAW 1-5, ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ and ZST archives.
The destination directory must not exist yet.

Options:
  -d, --dest <dir>       Destination directory (default: archive base name
                         without extension in the current directory)
      --selected <names> Extract only the listed entries; comma-separated,
                         repeatable; a folder selects its whole subtree
      --password <pw>    Password for FAW 4/5 archives (or env FAWUSK_PASSWORD)
      --max-files <N>    Maximum number of extracted entries
      --max-total-mb <N> Maximum total uncompressed size in MiB
      --max-entry-mb <N> Maximum uncompressed size of one entry in MiB
      --max-depth <N>    Maximum archive path depth in components (default 64)
      --yes              Allow extraction of an archive with warnings/blocks at
                         your own risk; requires an intact archive and a scan
                         covering all entries (damaged or partially scanned
                         archives are never overridden)
      --quiet, -q        Suppress normal output
  -h, --help             Show this help

Every entry goes through the same CustomAV pipeline as the GUI and is only
published when CustomAV permits it (or --yes grants risk consent).

Password safety: --password is visible to other processes and may stay in
shell history; prefer FAWUSK_PASSWORD.
`)
}

func printCLIListHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk list [options] <archive>

Prints archive entries without extracting them: type (d directory, - file,
l symlink), mode, size and name ("name -> target" for FAW 4 symlinks).

Options:
      --password <pw>   Password for FAW 4/5 archives (or env FAWUSK_PASSWORD)
  -h, --help            Show this help
`)
}

func printCLIVerifyHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk verify [options] <archive>

Checks the integrity of the whole archive: headers, catalogue, block checksums and
per-file SHA-256/CRC where the format provides them. Exit code 0 means the
archive is intact; 1 means corruption or an error.

FAW 4 archives with a recovery record may be restored from that record by the
reader if they are damaged. verify reports that as a failure (the archive was
damaged); run verify again or use "fawusk repair" explicitly.

Options:
      --password <pw>   Password for encrypted FAW 4/5 archives (or env
                        FAWUSK_PASSWORD)
  -h, --help            Show this help
`)
}

func printCLIRepairHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: fawusk repair [options] <archive>

Repairs a FAW 4 archive (or volume set) or a single-file FAW 5 archive in
place using its recovery records. Only archives created with --recovery 1..5
contain recovery data.
Exit code 0: archive intact or repaired; 1: unsupported archive, no recovery
record, or damage beyond redundancy.

Options:
      --password <pw>   Password for an encrypted FAW 5 archive (FAW 4 repair
                        works on raw blocks and does not need it)
  -h, --help            Show this help
`)
}
