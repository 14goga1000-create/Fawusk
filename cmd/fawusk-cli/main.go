package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"engine/v2/faw5"
	"engine/v2/zipfast"
	fmt "fawusk/cmd/fawusk-cli/litefmt"
)

const versionText = "Fawusk CLI 1.7 (Engine 4.5.0)"

const (
	maxEntries    = 1_000_000
	maxDepth      = 128
	maxEntryBytes = uint64(16) << 30
	maxTotalBytes = uint64(32) << 30
)

const usageText = `Fawusk CLI — лёгкий консольный архиватор (FAW 5 и ZIP, быстрый режим)

Подсказка: выполните "fawusk-cli help", чтобы увидеть список команд.
Без аргументов в консоли открывается интерактивный режим (команда help работает внутри него).

Использование:
  fawusk-cli pack -o <архив.faw|.zip> [--format faw5|zip] [--password <пароль>] <файлы/папки...>
  fawusk-cli unpack <архив> [-d <папка>] [--password <пароль>]
  fawusk-cli list <архив> [--password <пароль>]
  fawusk-cli verify <архив> [--password <пароль>]
  fawusk-cli help [команда] | version

Алиасы: extract = unpack, test = verify.
Пароль: FAWUSK_PASSWORD в окружении надёжнее, чем --password (аргументы видны в списке процессов).

Форматы:
  .faw — FAW 5 (быстрый режим, пароль поддерживается)
  .zip — ZIP Deflate BestSpeed (создание с паролем не поддерживается; чтение зашифрованных ZIP — да)
Формат при распаковке определяется по сигнатуре файла; существующие файлы не перезаписываются.
Коды возврата: 0 — успех, 1 — ошибка, 2 — ошибка аргументов.
`

const packHelpText = `Использование:
  fawusk-cli pack -o <архив.faw|.zip> [--format faw5|zip] [--password <пароль>] <файлы/папки...>

Примеры:
  fawusk-cli pack -o backup.faw --format faw5 docs
  set FAWUSK_PASSWORD=secret && fawusk-cli pack -o backup.faw docs
  fawusk-cli pack -o docs.zip --format zip docs

Формат определяется по расширению (-o .faw или .zip) или флагом --format.
ZIP в CLI создаётся без пароля (Deflate BestSpeed); FAW 5 поддерживает пароль.
Существующий архив и архив внутри папки-источника не создаются.
`

const unpackHelpText = `Использование:
  fawusk-cli unpack <архив> [-d <папка>] [--password <пароль>]
  fawusk-cli extract <архив> [-d <папка>] [--password <пароль>]   (алиас)

Без -d файлы распаковываются в папку с именем архива рядом с ним.
Формат (FAW 5 или ZIP) определяется по сигнатуре файла.
Папка назначения должна не существовать; файлы не перезаписываются.
`

const listHelpText = `Использование:
  fawusk-cli list <архив> [--password <пароль>]

Показывает содержимое архива FAW 5 или ZIP: размер, тип и путь записи.
`

const verifyHelpText = `Использование:
  fawusk-cli verify <архив> [--password <пароль>]
  fawusk-cli test <архив> [--password <пароль>]   (алиас)

Проверяет целостность архива FAW 5 или ZIP без записи файлов на диск.
`

const helpHelpText = `Использование:
  fawusk-cli help [команда]

Без аргумента показывает общую справку. С именем команды — подробную:
  fawusk-cli help pack
  fawusk-cli help unpack
  fawusk-cli help list
  fawusk-cli help verify

В интерактивном режиме (запуск без аргументов в консоли) доступны также:
  cd <папка>, pwd, ls / dir, clear / cls, exit / quit
`

const versionHelpText = `Использование:
  fawusk-cli version
  fawusk-cli --version

Показывает версию Fawusk CLI и движка.
`

const commandListText = `Команды:
  pack     создать архив FAW 5 или ZIP
  unpack   распаковать архив (алиас: extract)
  list     показать содержимое архива
  verify   проверить целостность (алиас: test)
  version  версия CLI и движка
  help     эта справка (help <команда> — подробнее)

В интерактивном режиме: cd, pwd, ls / dir, clear / cls, exit / quit.
`

func main() {
	initConsole()
	if len(os.Args) == 1 && stdinIsTerminal() {
		os.Exit(runInteractive(os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func readInteractiveLine(r io.Reader) (string, bool) {
	var b []byte
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				return strings.TrimRight(string(b), "\r"), true
			}
			b = append(b, buf[0])
		}
		if err != nil {
			if len(b) > 0 {
				return strings.TrimRight(string(b), "\r"), true
			}
			return "", false
		}
	}
}

func splitCommandLine(line string) ([]string, error) {
	var args []string
	var cur []byte
	inSingle, inDouble, started := false, false, false
	flush := func() {
		if started {
			args = append(args, string(cur))
			cur = cur[:0]
			started = false
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			} else {
				cur = append(cur, c)
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			} else {
				cur = append(cur, c)
			}
		default:
			switch c {
			case ' ', '\t', '\r', '\n':
				flush()
			case '\'':
				inSingle = true
				started = true
			case '"':
				inDouble = true
				started = true
			default:
				cur = append(cur, c)
				started = true
			}
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("незакрытая кавычка")
	}
	flush()
	return args, nil
}

func printCommandHelp(name string, stdout, stderr io.Writer) int {
	switch strings.ToLower(name) {
	case "pack":
		fmt.Fprint(stdout, packHelpText)
	case "unpack", "extract":
		fmt.Fprint(stdout, unpackHelpText)
	case "list":
		fmt.Fprint(stdout, listHelpText)
	case "verify", "test":
		fmt.Fprint(stdout, verifyHelpText)
	case "help", "?", "--help", "-h":
		fmt.Fprint(stdout, helpHelpText)
	case "version", "--version":
		fmt.Fprint(stdout, versionHelpText)
	default:
		fmt.Fprintf(stderr, "ошибка: неизвестная команда %q\n", name)
		fmt.Fprint(stderr, commandListText)
		return 2
	}
	return 0
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func listCurrentDir(args []string, stdout, stderr io.Writer) {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка: %v\n", err)
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			fmt.Fprintf(stdout, "<DIR>  %s/\n", name)
		} else {
			info, ierr := e.Info()
			if ierr == nil {
				fmt.Fprintf(stdout, "%12d  %s\n", info.Size(), name)
			} else {
				fmt.Fprintln(stdout, name)
			}
		}
	}
}

func runInteractive(stdin io.Reader, stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, versionText+" — интерактивный режим")
	fmt.Fprintln(stdout, "Введите \"help\" для списка команд, \"exit\" — для выхода.")
	fmt.Fprintln(stdout, "В командной строке справка доступна так: fawusk-cli help")
	for {
		fmt.Fprint(stdout, "fawusk-cli> ")
		line, ok := readInteractiveLine(stdin)
		if !ok {
			fmt.Fprintln(stdout)
			return 0
		}
		args, err := splitCommandLine(line)
		if err != nil {
			fmt.Fprintf(stderr, "ошибка: %v\n", err)
			continue
		}
		if len(args) == 0 {
			continue
		}
		switch args[0] {
		case "exit", "quit":
			return 0
		case "clear", "cls":
			fmt.Fprint(stdout, "\x1b[2J\x1b[H")
		case "pwd":
			wd, err := os.Getwd()
			if err != nil {
				fmt.Fprintf(stderr, "ошибка: %v\n", err)
			} else {
				fmt.Fprintln(stdout, wd)
			}
		case "cd":
			target := args[1:]
			if len(target) == 0 {
				home, herr := os.UserHomeDir()
				if herr != nil {
					fmt.Fprintf(stderr, "ошибка: %v\n", herr)
					continue
				}
				target = []string{home}
			}
			if err := os.Chdir(target[0]); err != nil {
				fmt.Fprintf(stderr, "ошибка: %v\n", err)
			}
		case "ls", "dir":
			listCurrentDir(args[1:], stdout, stderr)
		case "?":
			fmt.Fprint(stdout, usageText)
		default:
			run(args, stdout, stderr)
		}
	}
}

func cliPasswordValue(vals map[string]string, set map[string]bool) (bool, string) {
	if set["password"] {
		return true, vals["password"]
	}
	if pw, ok := os.LookupEnv("FAWUSK_PASSWORD"); ok && pw != "" {
		return true, pw
	}
	return false, ""
}

type archiveFormat int

const (
	formatUnknown archiveFormat = iota
	formatFAW5
	formatZIP
)

func (f archiveFormat) String() string {
	switch f {
	case formatFAW5:
		return "FAW 5"
	case formatZIP:
		return "ZIP"
	default:
		return "неизвестно"
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "help", "--help", "-h", "?":
		if len(rest) == 0 {
			fmt.Fprint(stdout, usageText)
			return 0
		}
		return printCommandHelp(rest[0], stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, versionText)
		return 0
	case "pack":
		return cmdPack(rest, stdout, stderr)
	case "unpack", "extract":
		return cmdUnpack(rest, stdout, stderr)
	case "list":
		return cmdList(rest, stdout, stderr)
	case "verify", "test":
		return cmdVerify(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "ошибка: неизвестная команда %q\n\n", cmd)
		fmt.Fprint(stderr, usageText)
		return 2
	}
}

func usageErr(stderr io.Writer, format string, a ...any) int {
	fmt.Fprintf(stderr, "ошибка: "+format+"\n", a...)
	return 2
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "ошибка: %v\n", err)
	return 1
}

func parseFlags(args []string, valueFlags map[string]string) (map[string]string, map[string]bool, []string, error) {
	vals := make(map[string]string)
	set := make(map[string]bool)
	var pos []string
	end := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if end || a == "" || a == "-" || !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		if a == "--" {
			end = true
			continue
		}
		name := a
		val := ""
		hasVal := false
		if j := strings.IndexByte(a, '='); j >= 0 {
			name = a[:j]
			val = a[j+1:]
			hasVal = true
		}
		key, ok := valueFlags[name]
		if !ok {
			return nil, nil, nil, fmt.Errorf("неизвестный параметр %s", name)
		}
		if !hasVal {
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("параметр %s требует значения", name)
			}
			i++
			val = args[i]
		}
		vals[key] = val
		set[key] = true
	}
	return vals, set, pos, nil
}

func cmdPack(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		return printCommandHelp("pack", stdout, stderr)
	}
	vals, set, pos, err := parseFlags(args, map[string]string{
		"-o":         "out",
		"--output":   "out",
		"--format":   "format",
		"--password": "password",
	})
	if err != nil {
		return usageErr(stderr, "%v", err)
	}
	out, ok := vals["out"]
	if !ok || out == "" {
		return usageErr(stderr, "укажите выходной файл: -o <архив.faw|.zip>")
	}
	if len(pos) == 0 {
		return usageErr(stderr, "укажите хотя бы один файл или папку для упаковки")
	}
	format := ""
	if set["format"] {
		format = strings.ToLower(vals["format"])
		if format != "faw5" && format != "zip" {
			return usageErr(stderr, "неизвестный формат %q: допустимы faw5 и zip", vals["format"])
		}
	}
	inferred := ""
	lowerOut := strings.ToLower(out)
	switch {
	case strings.HasSuffix(lowerOut, ".faw"):
		inferred = "faw5"
	case strings.HasSuffix(lowerOut, ".zip"):
		inferred = "zip"
	default:
		return usageErr(stderr, "выходной файл должен оканчиваться на .faw (FAW 5) или .zip (ZIP): %s", out)
	}
	if format == "" {
		format = inferred
	} else if format != inferred {
		return usageErr(stderr, "формат %s не соответствует расширению файла %s", format, out)
	}
	passwordSet, password := cliPasswordValue(vals, set)
	if passwordSet && password == "" {
		return usageErr(stderr, "пароль не может быть пустым")
	}
	if format == "zip" && passwordSet {
		return usageErr(stderr, "ZIP в лёгком CLI не поддерживает пароль (используйте FAW 5)")
	}
	if err := validateOutputOutsideInputs(out, pos); err != nil {
		return fail(stderr, err)
	}
	if _, err := os.Lstat(out); err == nil {
		return fail(stderr, fmt.Errorf("файл %s уже существует", out))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fail(stderr, err)
	}
	if format == "faw5" {
		err = packFAW5(out, pos, passwordSet, password)
	} else {
		err = packZIP(out, pos)
	}
	if err != nil {
		return fail(stderr, err)
	}
	info, err := os.Stat(out)
	if err != nil {
		return fail(stderr, err)
	}
	label := "FAW 5, быстрый режим"
	if format == "zip" {
		label = "ZIP, Deflate BestSpeed"
	}
	fmt.Fprintf(stdout, "Готово: %s (%s, %d байт)\n", out, label, info.Size())
	return 0
}

func validateOutputOutsideInputs(out string, inputs []string) error {
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	outAbs = filepath.Clean(outAbs)
	compare := func(p string) string {
		if os.PathSeparator == '\\' {
			return strings.ToLower(p)
		}
		return p
	}
	for _, root := range inputs {
		if root == "" {
			continue
		}
		inAbs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		inAbs = filepath.Clean(inAbs)
		info, err := os.Stat(inAbs)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if compare(outAbs) == compare(inAbs) {
				return fmt.Errorf("выходной архив совпадает с исходным файлом: %s", root)
			}
			continue
		}
		rel, err := filepath.Rel(compare(inAbs), compare(outAbs))
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)) {
			return fmt.Errorf("выходной архив не может находиться внутри папки-источника: %s", root)
		}
	}
	return nil
}

func createTempOutput(out string) (*os.File, string, error) {
	dir := filepath.Dir(out)
	f, err := os.CreateTemp(dir, "."+filepath.Base(out)+".tmp-*")
	if err != nil {
		return nil, "", fmt.Errorf("не удалось создать временный файл для %s: %w", out, err)
	}
	return f, f.Name(), nil
}

func finishTempOutput(f *os.File, tmp, out string) error {
	_ = f.Chmod(0o644)
	if err := f.Close(); err != nil {
		return err
	}
	return finishTempPath(tmp, out)
}

func finishTempPath(tmp, out string) error {
	_ = os.Chmod(tmp, 0o644)
	if err := os.Link(tmp, out); err == nil {
		_ = os.Remove(tmp)
		return nil
	} else if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("файл %s уже существует", out)
	}
	if _, err := os.Lstat(out); err == nil {
		return fmt.Errorf("файл %s уже существует", out)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp, out); err != nil {
		if _, statErr := os.Lstat(out); statErr == nil {
			return fmt.Errorf("файл %s уже существует", out)
		}
		return fmt.Errorf("не удалось сохранить %s: %w", out, err)
	}
	return nil
}

func faw5Friendly(err error) error {
	switch {
	case errors.Is(err, faw5.ErrPasswordRequired):
		return errors.New("требуется пароль")
	case errors.Is(err, faw5.ErrPasswordWrong):
		return errors.New("неверный пароль")
	case errors.Is(err, faw5.ErrCorrupt):
		return errors.New("архив повреждён")
	case errors.Is(err, faw5.ErrLimit):
		return errors.New("превышен лимит распаковки")
	}
	return err
}

func packFAW5(out string, inputs []string, passwordSet bool, password string) error {
	opts := faw5.DefaultOptions()
	opts.Level = faw5.LevelFast
	opts.Codec = faw5.CodecAuto
	if passwordSet {
		opts.Password = []byte(password)
	}
	f, tmp, err := createTempOutput(out)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if _, err := faw5.Pack(f, inputs, opts); err != nil {
		return fmt.Errorf("упаковка FAW 5: %w", faw5Friendly(err))
	}
	if err := finishTempOutput(f, tmp, out); err != nil {
		return err
	}
	done = true
	return nil
}

type zipEntry struct {
	disk  string
	name  string
	info  fs.FileInfo
	isDir bool
}

func validateArchiveName(name string) error {
	if name == "" || len(name) > 4096 {
		return errors.New("пустое или слишком длинное имя")
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") {
		return errors.New("абсолютный путь или лишний слэш")
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || c == '\\' || c == ':' {
			return errors.New("недопустимый символ в имени")
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("недопустимый сегмент пути")
		}
		if len(part) > 255 {
			return errors.New("слишком длинный сегмент пути")
		}
		if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return errors.New("недопустимое окончание сегмента пути")
		}
		base := part
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		base = strings.ToUpper(strings.TrimRight(base, " ."))
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$",
			"COM0", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
			"LPT0", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return errors.New("зарезервированное имя Windows")
		}
	}
	return nil
}

func collectZIPEntries(inputs []string) ([]zipEntry, error) {
	entries := make([]zipEntry, 0, 16)
	seen := make(map[string]bool)
	seenNames := make(map[string]string)
	add := func(disk, name string, info fs.FileInfo, isDir bool) error {
		clean := strings.TrimSuffix(name, "/")
		if err := validateArchiveName(clean); err != nil {
			return fmt.Errorf("недопустимое имя %q: %w", name, err)
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			return fmt.Errorf("повторяющееся имя в архиве: %s", clean)
		}
		if len(entries) >= 100000 {
			return errors.New("слишком много файлов и папок в архиве: максимум 100000")
		}
		seen[key] = isDir
		seenNames[key] = clean
		entries = append(entries, zipEntry{disk: disk, name: clean, info: info, isDir: isDir})
		return nil
	}
	for _, root := range inputs {
		if root == "" {
			return nil, errors.New("пустой путь в списке входов")
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		abs = filepath.Clean(abs)
		base := filepath.Base(abs)
		if base == "." || base == string(filepath.Separator) || base == "/" || base == `\` {
			return nil, fmt.Errorf("недопустимый корневой путь: %s", root)
		}
		linfo, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("символические ссылки не поддерживаются: %s", root)
		}
		if linfo.Mode().IsRegular() {
			if err := add(abs, filepath.ToSlash(base), linfo, false); err != nil {
				return nil, err
			}
			continue
		}
		if !linfo.IsDir() {
			return nil, fmt.Errorf("неподдерживаемый тип файла (не обычный файл и не папка): %s", root)
		}
		if err := add(abs, filepath.ToSlash(base), linfo, true); err != nil {
			return nil, err
		}
		err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return fmt.Errorf("%s: %w", p, werr)
			}
			if p == abs {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("символические ссылки не поддерживаются: %s", p)
			}
			rel := p
			if len(p) > len(abs) && p[len(abs)] == os.PathSeparator && strings.HasPrefix(p, abs) {
				rel = p[len(abs)+1:]
			} else {
				var rerr error
				rel, rerr = filepath.Rel(abs, p)
				if rerr != nil {
					return rerr
				}
			}
			name := filepath.ToSlash(base) + "/" + filepath.ToSlash(rel)
			info, ierr := d.Info()
			if ierr != nil {
				return ierr
			}
			if d.IsDir() {
				return add(p, name, info, true)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("неподдерживаемый тип файла: %s", p)
			}
			return add(p, name, info, false)
		})
		if err != nil {
			return nil, err
		}
	}
	for _, e := range entries {
		parts := strings.Split(strings.ToLower(e.name), "/")
		for k := 1; k < len(parts); k++ {
			prefix := strings.Join(parts[:k], "/")
			if isDir, ok := seen[prefix]; ok && !isDir {
				return nil, fmt.Errorf("конфликт имён в архиве: %s и %s", seenNames[prefix], e.name)
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries, nil
}

func packZIP(out string, inputs []string) error {
	entries, err := collectZIPEntries(inputs)
	if err != nil {
		return fmt.Errorf("ZIP: %w", err)
	}
	f, tmp, err := createTempOutput(out)
	if err != nil {
		return err
	}
	_ = f.Close()
	done := false
	defer func() {
		if !done {
			_ = os.Remove(tmp)
		}
	}()
	zw, err := zipfast.CreateFast(tmp)
	if err != nil {
		return fmt.Errorf("ZIP: %w", err)
	}
	for _, e := range entries {
		name := e.name
		if e.isDir {
			name += "/"
		}
		if e.isDir {
			if err := zw.AddMode(name, nil, zipfast.MethodStore, e.info.ModTime().UTC(), e.info.Mode()); err != nil {
				_ = zw.Close()
				return fmt.Errorf("ZIP: %w", err)
			}
			continue
		}
		w, err := zw.CreateMode(name, zipfast.MethodDeflate, e.info.ModTime().UTC(), e.info.Mode())
		if err != nil {
			_ = zw.Close()
			return fmt.Errorf("ZIP: %w", err)
		}
		src, err := os.Open(e.disk)
		if err != nil {
			_ = w.Close()
			_ = zw.Close()
			return err
		}
		_, cerr := io.Copy(w, src)
		ferr := src.Close()
		wcerr := w.Close()
		if cerr != nil {
			_ = zw.Close()
			return fmt.Errorf("ZIP: %s: %w", e.name, cerr)
		}
		if ferr != nil {
			_ = zw.Close()
			return ferr
		}
		if wcerr != nil {
			_ = zw.Close()
			return fmt.Errorf("ZIP: %s: %w", e.name, wcerr)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("ZIP: %w", err)
	}
	if err := finishTempPath(tmp, out); err != nil {
		return err
	}
	done = true
	return nil
}

func extractLimits() faw5.ExtractLimits {
	return faw5.ExtractLimits{
		MaxFiles:      maxEntries,
		MaxTotalBytes: maxTotalBytes,
		MaxEntryBytes: maxEntryBytes,
		MaxDepth:      maxDepth,
	}
}

func detectFormatFile(path string) (archiveFormat, error) {
	f, err := os.Open(path)
	if err != nil {
		return formatUnknown, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return formatUnknown, err
	}
	if !info.Mode().IsRegular() {
		return formatUnknown, fmt.Errorf("не обычный файл: %s", path)
	}
	var buf [9]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return formatUnknown, err
	}
	b := buf[:n]
	if len(b) >= 8 && bytes.Equal(b[:8], []byte("FAWUSK\r\n")) {
		if len(b) >= 9 && b[8] == 5 {
			return formatFAW5, nil
		}
		return formatUnknown, fmt.Errorf("неподдерживаемая версия FAW (ожидается 5): %s", path)
	}
	if len(b) >= 4 && (bytes.Equal(b[:4], []byte{'P', 'K', 3, 4}) || bytes.Equal(b[:4], []byte{'P', 'K', 5, 6})) {
		return formatZIP, nil
	}
	return formatUnknown, fmt.Errorf("неизвестный формат архива (поддерживаются только FAW 5 и ZIP): %s", path)
}

func defaultDest(archive string) string {
	base := filepath.Base(archive)
	lower := strings.ToLower(base)
	switch {
	case strings.HasSuffix(lower, ".faw.001"):
		base = base[:len(base)-len(".faw.001")]
	case strings.HasSuffix(lower, ".faw"), strings.HasSuffix(lower, ".zip"):
		base = base[:len(base)-4]
	}
	if base == "" || base == "." || base == ".." {
		base = "unpacked"
	}
	return base
}

func openFAW5(path string, passwordSet bool, password string) (*faw5.Archive, error) {
	var opts faw5.OpenOptions
	if passwordSet {
		opts.Password = []byte(password)
	}
	arc, err := faw5.Open(path, opts)
	if err != nil {
		return nil, fmt.Errorf("открытие FAW 5: %w", faw5Friendly(err))
	}
	return arc, nil
}

func safeTarget(root, name string) (string, error) {
	target := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("недопустимый путь в архиве: %s", name)
	}
	return target, nil
}

func ensureSafeDirs(root, relDir string) error {
	if relDir == "." || relDir == "" {
		return nil
	}
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(relDir), "/") {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(cur, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			info, err = os.Lstat(cur)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("небезопасный путь (символическая ссылка): %s", cur)
		}
		if !info.IsDir() {
			return fmt.Errorf("небезопасный путь (не папка): %s", cur)
		}
	}
	return nil
}

func unpackFAW5(path, dest string, passwordSet bool, password string) error {
	arc, err := openFAW5(path, passwordSet, password)
	if err != nil {
		return err
	}
	defer arc.Close()
	root, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("папка назначения уже существует: %s", dest)
		}
		return err
	}
	if err := arc.ExtractTo(root, faw5.ExtractOptions{Overwrite: false, Limits: extractLimits()}); err != nil {
		_ = os.RemoveAll(root)
		return fmt.Errorf("распаковка FAW 5: %w", faw5Friendly(err))
	}
	return nil
}

type zipItem struct {
	f     zipfast.Entry
	raw   string
	name  string
	isDir bool
}

func validateZIPEntries(entries []zipfast.Entry) ([]zipItem, error) {
	if maxEntries > 0 && len(entries) > maxEntries {
		return nil, fmt.Errorf("ZIP: слишком много записей (%d, лимит %d)", len(entries), maxEntries)
	}
	items := make([]zipItem, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	seenNames := make(map[string]string, len(entries))
	var totalDeclared uint64
	for _, f := range entries {
		mode := f.Mode
		if mode&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("ZIP: символические ссылки запрещены: %s", f.Name)
		}
		isDir := mode.IsDir() || f.IsDir || strings.HasSuffix(f.Name, "/")
		if isDir {
			if mode&^(os.ModeDir|os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
				return nil, fmt.Errorf("ZIP: особый тип файла запрещён: %s", f.Name)
			}
		} else if !mode.IsRegular() {
			return nil, fmt.Errorf("ZIP: особый тип файла запрещён: %s", f.Name)
		}
		name := strings.TrimSuffix(f.Name, "/")
		if err := validateArchiveName(name); err != nil {
			return nil, fmt.Errorf("ZIP: недопустимое имя %q: %w", f.Name, err)
		}
		if len(strings.Split(name, "/")) > maxDepth {
			return nil, fmt.Errorf("ZIP: слишком глубокая вложенность: %s", name)
		}
		if isDir && f.Size != 0 {
			return nil, fmt.Errorf("ZIP: некорректный размер папки: %s", f.Name)
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("ZIP: повторяющаяся запись: %s", name)
		}
		seen[key] = isDir
		seenNames[key] = name
		if !isDir {
			if f.Size > maxEntryBytes {
				return nil, fmt.Errorf("ZIP: файл больше лимита (%d байт): %s", maxEntryBytes, name)
			}
			if f.Size > maxTotalBytes-totalDeclared {
				return nil, fmt.Errorf("ZIP: превышен общий лимит распаковки (%d байт)", maxTotalBytes)
			}
			totalDeclared += f.Size
		}
		items = append(items, zipItem{f: f, raw: f.Name, name: name, isDir: isDir})
	}
	for _, it := range items {
		parts := strings.Split(strings.ToLower(it.name), "/")
		for k := 1; k < len(parts); k++ {
			prefix := strings.Join(parts[:k], "/")
			if isDir, ok := seen[prefix]; ok && !isDir {
				return nil, fmt.Errorf("ZIP: конфликт имён: %s и %s", seenNames[prefix], it.name)
			}
		}
	}
	return items, nil
}

func unpackZIP(path, dest, password string) error {
	zr, err := zipfast.OpenWithPassword(path, password)
	if err != nil {
		return fmt.Errorf("открытие ZIP: %w", err)
	}
	defer zr.Close()
	items, err := validateZIPEntries(zr.Entries())
	if err != nil {
		return err
	}
	root, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("папка назначения уже существует: %s", dest)
		}
		return err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(root)
		}
	}()
	type dirSnap struct {
		path string
		mode fs.FileMode
		mt   time.Time
	}
	var dirs []dirSnap
	var totalActual uint64
	for _, it := range items {
		target, err := safeTarget(root, it.name)
		if err != nil {
			return fmt.Errorf("ZIP: %w", err)
		}
		if it.isDir {
			if err := ensureSafeDirs(root, it.name); err != nil {
				return fmt.Errorf("ZIP: %w", err)
			}
			info, err := os.Lstat(target)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return fmt.Errorf("ZIP: небезопасный путь: %s", it.name)
			}
			perm := it.f.Mode.Perm()
			if perm == 0 {
				perm = 0o755
			}
			dirs = append(dirs, dirSnap{path: target, mode: perm, mt: it.f.Modified})
			continue
		}
		parent := filepath.Dir(target)
		relParent, err := filepath.Rel(root, parent)
		if err != nil {
			return fmt.Errorf("ZIP: небезопасный путь: %s", it.name)
		}
		if err := ensureSafeDirs(root, relParent); err != nil {
			return fmt.Errorf("ZIP: %w", err)
		}
		if _, err := os.Lstat(target); err == nil {
			return fmt.Errorf("ZIP: цель уже существует: %s", it.name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		rc, err := zr.Open(it.raw)
		if err != nil {
			_ = out.Close()
			_ = os.Remove(target)
			return fmt.Errorf("ZIP: %s: %w", it.name, err)
		}
		declared := it.f.Size
		limit := declared
		if maxEntryBytes-limit < 0 {
			limit = maxEntryBytes
		}
		if rem := maxTotalBytes - totalActual; limit > rem {
			limit = rem
		}
		n, cerr := io.Copy(out, io.LimitReader(rc, int64(limit)+1))
		rerr := rc.Close()
		werr := out.Close()
		if cerr != nil || rerr != nil || werr != nil {
			_ = os.Remove(target)
			if cerr != nil {
				return fmt.Errorf("ZIP: %s: %w", it.name, cerr)
			}
			if rerr != nil {
				return fmt.Errorf("ZIP: %s: %w", it.name, rerr)
			}
			return werr
		}
		if uint64(n) > limit {
			_ = os.Remove(target)
			return fmt.Errorf("ZIP: превышен лимит распаковки: %s", it.name)
		}
		if uint64(n) != declared {
			_ = os.Remove(target)
			return fmt.Errorf("ZIP: размер записи не совпал с заголовком: %s", it.name)
		}
		totalActual += uint64(n)
		perm := it.f.Mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		_ = os.Chmod(target, perm)
		if !it.f.Modified.IsZero() {
			_ = os.Chtimes(target, it.f.Modified, it.f.Modified)
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		d := dirs[i]
		if d.mode != 0 {
			_ = os.Chmod(d.path, d.mode)
		}
		if !d.mt.IsZero() {
			_ = os.Chtimes(d.path, d.mt, d.mt)
		}
	}
	success = true
	return nil
}

func cmdUnpack(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		return printCommandHelp("unpack", stdout, stderr)
	}
	vals, set, pos, err := parseFlags(args, map[string]string{
		"-d":         "dest",
		"--dest":     "dest",
		"--password": "password",
	})
	if err != nil {
		return usageErr(stderr, "%v", err)
	}
	if len(pos) != 1 {
		return usageErr(stderr, "укажите ровно один архив: unpack <архив> [-d <папка>]")
	}
	archivePath := pos[0]
	format, err := detectFormatFile(archivePath)
	if err != nil {
		return fail(stderr, err)
	}
	passwordSet, password := cliPasswordValue(vals, set)
	if passwordSet && password == "" {
		return usageErr(stderr, "пароль не может быть пустым")
	}

	dest := vals["dest"]
	if set["dest"] && dest == "" {
		return usageErr(stderr, "пустой путь назначения")
	}
	if !set["dest"] {
		dest = defaultDest(archivePath)
	}
	if _, err := os.Lstat(dest); err == nil {
		return fail(stderr, fmt.Errorf("папка назначения уже существует: %s", dest))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fail(stderr, err)
	}
	if format == formatFAW5 {
		err = unpackFAW5(archivePath, dest, passwordSet, password)
	} else {
		err = unpackZIP(archivePath, dest, password)
	}
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Распаковано: %s (%s) → %s\n", archivePath, format, dest)
	return 0
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		return printCommandHelp("list", stdout, stderr)
	}
	vals, set, pos, err := parseFlags(args, map[string]string{"--password": "password"})
	if err != nil {
		return usageErr(stderr, "%v", err)
	}
	if len(pos) != 1 {
		return usageErr(stderr, "укажите ровно один архив: list <архив>")
	}
	format, err := detectFormatFile(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	passwordSet, password := cliPasswordValue(vals, set)
	if passwordSet && password == "" {
		return usageErr(stderr, "пароль не может быть пустым")
	}

	if format == formatFAW5 {
		arc, err := openFAW5(pos[0], passwordSet, password)
		if err != nil {
			return fail(stderr, err)
		}
		defer arc.Close()
		for _, e := range arc.Entries() {
			printListEntry(stdout, e.Name, e.IsDir, e.Size)
		}
		return 0
	}
	zr, err := zipfast.OpenWithPassword(pos[0], password)
	if err != nil {
		return fail(stderr, fmt.Errorf("открытие ZIP: %w", err))
	}
	defer zr.Close()
	for _, f := range zr.Entries() {
		isDir := f.IsDir || f.Mode.IsDir() || strings.HasSuffix(f.Name, "/")
		printListEntry(stdout, f.Name, isDir, f.Size)
	}
	return 0
}

func printListEntry(w io.Writer, name string, isDir bool, size uint64) {
	if isDir {
		fmt.Fprintf(w, "%12s  %s/\n", "<DIR>", strings.TrimSuffix(name, "/"))
		return
	}
	fmt.Fprintf(w, "%12d  %s\n", size, name)
}

func cmdVerify(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		return printCommandHelp("verify", stdout, stderr)
	}
	vals, set, pos, err := parseFlags(args, map[string]string{"--password": "password"})
	if err != nil {
		return usageErr(stderr, "%v", err)
	}
	if len(pos) != 1 {
		return usageErr(stderr, "укажите ровно один архив: verify <архив>")
	}
	format, err := detectFormatFile(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	passwordSet, password := cliPasswordValue(vals, set)
	if passwordSet && password == "" {
		return usageErr(stderr, "пароль не может быть пустым")
	}

	if format == formatFAW5 {
		arc, err := openFAW5(pos[0], passwordSet, password)
		if err != nil {
			return fail(stderr, err)
		}
		defer arc.Close()
		if err := arc.Verify(); err != nil {
			return fail(stderr, fmt.Errorf("проверка FAW 5: %w", faw5Friendly(err)))
		}
		st := arc.Stats()
		fmt.Fprintf(stdout, "OK FAW 5: файлов %d, папок %d, байт %d\n", st.Files, st.Dirs, st.RawBytes)
		return 0
	}
	zr, err := zipfast.OpenWithPassword(pos[0], password)
	if err != nil {
		return fail(stderr, fmt.Errorf("открытие ZIP: %w", err))
	}
	defer zr.Close()
	items, err := validateZIPEntries(zr.Entries())
	if err != nil {
		return fail(stderr, fmt.Errorf("проверка %w", err))
	}
	var files, dirs int
	var total uint64
	for _, it := range items {
		if it.isDir {
			dirs++
			continue
		}
		rc, err := zr.Open(it.raw)
		if err != nil {
			return fail(stderr, fmt.Errorf("проверка ZIP: %s: %w", it.name, err))
		}
		n, cerr := io.Copy(io.Discard, io.LimitReader(rc, int64(it.f.Size)+1))
		rerr := rc.Close()
		if cerr != nil {
			return fail(stderr, fmt.Errorf("проверка ZIP: %s: %w", it.name, cerr))
		}
		if rerr != nil {
			return fail(stderr, fmt.Errorf("проверка ZIP: %s: %w", it.name, rerr))
		}
		if uint64(n) != it.f.Size {
			return fail(stderr, fmt.Errorf("проверка ZIP: размер записи не совпал с заголовком: %s", it.name))
		}
		total += uint64(n)
		files++
	}
	fmt.Fprintf(stdout, "OK ZIP: файлов %d, папок %d, байт %d\n", files, dirs, total)
	return 0
}
