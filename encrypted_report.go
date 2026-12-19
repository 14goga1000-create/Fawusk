package main

// CustomAV Faw Edition 0.5.1 — encrypted report export (FAWSEC1).
//
// The wire format is the existing fawsecurity.Seal/Open envelope:
//
//	"FAWSEC1\x00" (8) || salt (16) || nonce (12) || AES-256-GCM ciphertext+tag
//
// Key derivation: PBKDF2-HMAC-SHA256, 200000 iterations, 32-byte key.
// The plaintext is the same JSON document as the ordinary report export.
// Passwords are never stored, logged or written into the report.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"fawusk/security/fawsecurity"
)

const (
	avReportEnvelopeExt    = ".fawsec"
	avReportMagic          = "FAWSEC1\x00"
	avReportPlainLimit     = 32 << 20 // mirrors fawsecurity envelopeLimit
	avReportEnvelopeHeader = 8 + 16 + 12
	avReportEnvelopeTag    = 16
	avReportEnvelopeMax    = avReportPlainLimit + avReportEnvelopeHeader + avReportEnvelopeTag
	avReportMinPasswordLen = 8
	avReportMaxPasswordLen = 4096
	avReportPasswordEnv    = "FAWUSK_REPORT_PASSWORD"
)

var (
	errAVReportMissing      = errors.New("customav report is missing")
	errAVReportEmptyPass    = errors.New("report password is empty")
	errAVReportShortPass    = errors.New("report password is too short")
	errAVReportLongPass     = errors.New("report password is too long")
	errAVReportTooLarge     = errors.New("report is too large for a FAWSEC1 envelope")
	errAVReportSealFailed   = errors.New("cannot encrypt report")
	errAVReportNotEnvelope  = errors.New("file is not a FAWSEC1 envelope")
	errAVReportDecrypt      = errors.New("report decryption failed (wrong password or corrupted file)")
	errAVReportNotReport    = errors.New("decrypted data is not a CustomAV report")
	errAVReportExists       = errors.New("report file already exists")
	errAVReportRead         = errors.New("cannot read report file")
	errAVReportWrite        = errors.New("cannot write report file")
	errAVReportInvalidValue = errors.New("invalid report value")
)

// validateAVReportNewPassword applies the policy for newly encrypted reports.
// Opening an existing envelope only checks non-empty/upper bound so that
// containers created by other FAWSEC1 implementations still open.
func validateAVReportNewPassword(password []byte) error {
	if len(password) == 0 {
		return errAVReportEmptyPass
	}
	if len(password) > avReportMaxPasswordLen {
		return errAVReportLongPass
	}
	if !utf8.Valid(password) || utf8.RuneCount(password) < avReportMinPasswordLen {
		return errAVReportShortPass
	}
	return nil
}

func validateAVReportOpenPassword(password []byte) error {
	if len(password) == 0 {
		return errAVReportEmptyPass
	}
	if len(password) > avReportMaxPasswordLen {
		return errAVReportLongPass
	}
	return nil
}

// avReportPlainJSON renders a report exactly like the ordinary JSON export.
func avReportPlainJSON(report *avResult) ([]byte, error) {
	if report == nil {
		return nil, errAVReportMissing
	}
	plain, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAVReportInvalidValue, err)
	}
	if len(plain) > avReportPlainLimit {
		return nil, errAVReportTooLarge
	}
	return plain, nil
}

// sealAVReport encrypts the report JSON into a FAWSEC1 envelope.
// The caller keeps ownership of password and should clear it after use.
func sealAVReport(report *avResult, password []byte) ([]byte, error) {
	if err := validateAVReportNewPassword(password); err != nil {
		return nil, err
	}
	plain, err := avReportPlainJSON(report)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	blob, err := fawsecurity.Seal(plain, password)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAVReportSealFailed, err)
	}
	return blob, nil
}

// isAVReportEnvelope reports whether blob starts with the FAWSEC1 magic and
// can hold at least one encrypted block. It does not authenticate anything.
func isAVReportEnvelope(blob []byte) bool {
	if len(blob) < avReportEnvelopeHeader+avReportEnvelopeTag || len(blob) > avReportEnvelopeMax {
		return false
	}
	return bytes.HasPrefix(blob, []byte(avReportMagic))
}

// decryptAVReport authenticates and decrypts a FAWSEC1 envelope, then parses
// the contained CustomAV report. Wrong passwords and tampered bytes are
// indistinguishable by design and return errAVReportDecrypt.
func decryptAVReport(blob, password []byte) (avResult, error) {
	var report avResult
	if len(blob) > avReportEnvelopeMax {
		return report, errAVReportTooLarge
	}
	if !isAVReportEnvelope(blob) {
		return report, errAVReportNotEnvelope
	}
	if err := validateAVReportOpenPassword(password); err != nil {
		return report, err
	}
	plain, err := fawsecurity.Open(blob, password)
	if err != nil {
		return report, errAVReportDecrypt
	}
	defer clear(plain)
	trimmed := bytes.TrimSpace(plain)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return report, errAVReportNotReport
	}
	if err := json.Unmarshal(trimmed, &report); err != nil {
		return report, errAVReportNotReport
	}
	if report.Engine == "" || report.Verdict == "" {
		return report, errAVReportNotReport
	}
	return report, nil
}

// saveEncryptedAVReportFile writes a new .fawsec file without overwriting an
// existing path (O_EXCL, 0600). A partially written file is removed on error.
func saveEncryptedAVReportFile(path string, report *avResult, password []byte) error {
	blob, err := sealAVReport(report, password)
	if err != nil {
		return err
	}
	defer clear(blob)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return errAVReportExists
		}
		return fmt.Errorf("%w: %v", errAVReportWrite, err)
	}
	_, werr := f.Write(blob)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return fmt.Errorf("%w: %v", errAVReportWrite, werr)
	}
	return nil
}

// readAVReportEnvelopeFile reads a regular .fawsec file with a bounded size.
func readAVReportEnvelopeFile(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAVReportRead, err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", errAVReportRead)
	}
	if st.Size() > avReportEnvelopeMax {
		return nil, errAVReportTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAVReportRead, err)
	}
	defer f.Close()
	blob, err := io.ReadAll(io.LimitReader(f, avReportEnvelopeMax+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAVReportRead, err)
	}
	if len(blob) > avReportEnvelopeMax {
		return nil, errAVReportTooLarge
	}
	return blob, nil
}

// readEncryptedAVReportFile reads and decrypts a .fawsec file.
func readEncryptedAVReportFile(path string, password []byte) (avResult, error) {
	blob, err := readAVReportEnvelopeFile(path)
	if err != nil {
		var zero avResult
		return zero, err
	}
	defer clear(blob)
	return decryptAVReport(blob, password)
}

// avReportErrorText maps core errors to short localized user messages.
// It is used by the Windows GUI (RU/EN via tr); CLI uses avReportCLIError.
func avReportErrorText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errAVReportEmptyPass):
		return tr("Введите пароль.")
	case errors.Is(err, errAVReportShortPass):
		return tr("Пароль слишком короткий: нужно не меньше 8 символов.")
	case errors.Is(err, errAVReportLongPass):
		return tr("Пароль слишком длинный (максимум 4096 байт).")
	case errors.Is(err, errAVReportMissing):
		return tr("Отчёт отсутствует.")
	case errors.Is(err, errAVReportTooLarge):
		return tr("Отчёт слишком большой для контейнера FAWSEC1 (максимум 32 МиБ).")
	case errors.Is(err, errAVReportNotEnvelope):
		return tr("Файл не является контейнером FAWSEC1 (повреждён или другого формата).")
	case errors.Is(err, errAVReportDecrypt):
		return tr("Неверный пароль или файл отчёта повреждён.")
	case errors.Is(err, errAVReportNotReport):
		return tr("Расшифрованные данные не являются отчётом CustomAV.")
	case errors.Is(err, errAVReportExists):
		return tr("Файл отчёта уже существует; выберите другое имя.")
	case errors.Is(err, errAVReportRead):
		return tr("Не удалось прочитать файл отчёта.")
	default:
		return tr("Не удалось сохранить или открыть зашифрованный отчёт: ") + err.Error()
	}
}

// avReportCLIError is the stable English stderr form for command-line mode.
func avReportCLIError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errAVReportEmptyPass):
		return "report password is empty"
	case errors.Is(err, errAVReportShortPass):
		return "report password is too short (minimum 8 characters)"
	case errors.Is(err, errAVReportLongPass):
		return "report password is too long (maximum 4096 bytes)"
	case errors.Is(err, errAVReportMissing):
		return "report is missing"
	case errors.Is(err, errAVReportTooLarge):
		return "report or envelope exceeds the 32 MiB FAWSEC1 limit"
	case errors.Is(err, errAVReportNotEnvelope):
		return "file is not a FAWSEC1 envelope"
	case errors.Is(err, errAVReportDecrypt):
		return "cannot decrypt report: wrong password or corrupted file"
	case errors.Is(err, errAVReportNotReport):
		return "decrypted data is not a CustomAV report"
	case errors.Is(err, errAVReportExists):
		return "report file already exists"
	default:
		return err.Error()
	}
}

type avCLIOptions struct {
	archive       string
	reportPath    string
	encrypted     bool
	passwordStdin bool
}

const avCLIUsage = "Usage: Fawusk --scan-customav archive.faw [--report new-report.json [--report-encrypted] [--report-password-stdin]]\n       Fawusk --decrypt-report report.fawsec [--report-password-stdin]\n       Password for encrypted reports: " + avReportPasswordEnv + " environment variable or --report-password-stdin (one line).\n       Encrypted report files use the FAWSEC1 envelope and the .fawsec extension."

// parseAVCLIArgs keeps the old forms valid:
//
//	--scan-customav archive
//	--scan-customav archive --report out.json
//
// and adds optional report flags in any order after the archive.
func parseAVCLIArgs(args []string) (avCLIOptions, error) {
	var o avCLIOptions
	if len(args) < 2 || args[0] != "--scan-customav" {
		return o, errors.New("invalid arguments")
	}
	o.archive = args[1]
	seenEncrypted, seenStdin := false, false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--report":
			if i+1 >= len(args) || o.reportPath != "" || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				return avCLIOptions{}, errors.New("--report requires a file path")
			}
			i++
			o.reportPath = args[i]
		case "--report-encrypted":
			if seenEncrypted {
				return avCLIOptions{}, errors.New("duplicate --report-encrypted")
			}
			seenEncrypted, o.encrypted = true, true
		case "--report-password-stdin":
			if seenStdin {
				return avCLIOptions{}, errors.New("duplicate --report-password-stdin")
			}
			seenStdin, o.passwordStdin = true, true
		default:
			return avCLIOptions{}, fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if o.encrypted && o.reportPath == "" {
		return avCLIOptions{}, errors.New("--report-encrypted requires --report <file>")
	}
	if o.passwordStdin && !o.encrypted {
		return avCLIOptions{}, errors.New("--report-password-stdin requires --report-encrypted")
	}
	return o, nil
}

// readAVReportPassword takes the password from stdin (one line, only the line
// terminator is removed) or from FAWUSK_REPORT_PASSWORD. Passwords are never
// accepted as command-line arguments, so they do not appear in process lists.
func readAVReportPassword(fromStdin bool) ([]byte, error) {
	if !fromStdin {
		pw := []byte(os.Getenv(avReportPasswordEnv))
		if len(pw) == 0 {
			return nil, fmt.Errorf("report password is missing: set %s or pass --report-password-stdin", avReportPasswordEnv)
		}
		return pw, nil
	}
	br := bufio.NewReaderSize(os.Stdin, avReportMaxPasswordLen+4)
	data, err := br.ReadSlice('\n')
	if err != nil && err != io.EOF {
		clear(data)
		if errors.Is(err, bufio.ErrBufferFull) {
			return nil, errors.New("report password line on stdin is too long")
		}
		return nil, fmt.Errorf("cannot read report password from stdin: %v", err)
	}
	data = bytes.TrimSuffix(data, []byte("\n"))
	data = bytes.TrimSuffix(data, []byte("\r"))
	if len(data) == 0 {
		return nil, errors.New("report password is empty (stdin)")
	}
	pw := append([]byte(nil), data...)
	clear(data)
	return pw, nil
}

// runDecryptReportCLI implements:
//
//	Fawusk --decrypt-report report.fawsec [--report-password-stdin]
//
// The decrypted report JSON goes to stdout only; nothing is written to disk.
// Exit codes: 0 ok, 3 read/decrypt error, 64 invalid arguments.
func runDecryptReportCLI(args []string) int {
	if len(args) < 2 || args[0] != "--decrypt-report" {
		fmt.Fprintln(os.Stderr, avCLIUsage)
		return 64
	}
	path := args[1]
	fromStdin := false
	for _, a := range args[2:] {
		if a != "--report-password-stdin" {
			fmt.Fprintln(os.Stderr, "Fawusk: unknown argument", a)
			fmt.Fprintln(os.Stderr, avCLIUsage)
			return 64
		}
		if fromStdin {
			fmt.Fprintln(os.Stderr, "Fawusk: duplicate --report-password-stdin")
			return 64
		}
		fromStdin = true
	}
	password, err := readAVReportPassword(fromStdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", err)
		return 64
	}
	defer clear(password)
	report, err := readEncryptedAVReportFile(path, password)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", avReportCLIError(err))
		return 3
	}
	out, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", err)
		return 3
	}
	out = append(out, '\n')
	if _, err := os.Stdout.Write(out); err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", err)
		return 3
	}
	return 0
}
