package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// Fawusk for Linux: the same native Go core (FAW/ZIP/RAR/7z/ISO/TAR readers,
// extraction, CustomAV) with a local web interface served on 127.0.0.1 and
// opened in the default browser. The command-line tools --scan-customav and
// --decrypt-report work unchanged.
func main() {
	settingsErr := startSettings()
	if len(os.Args) > 1 && os.Args[1] == "--scan-customav" {
		os.Exit(runAVCLI(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--decrypt-report" {
		os.Exit(runDecryptReportCLI(os.Args[1:]))
	}
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		fmt.Println("Fawusk " + appVersion + " for Linux")
		fmt.Println("  fawusk [--no-browser] [--port N] [path]   start the local interface (opens the browser)")
		fmt.Println("  fawusk --scan-customav archive.faw [--report report.json [--report-encrypted]]")
		fmt.Println("  fawusk --decrypt-report report.fawsec")
		return
	}
	noBrowser := false
	port := ""
	startPath := ""
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--no-browser":
			noBrowser = true
		case "--port":
			if i+1 < len(os.Args) {
				port = os.Args[i+1]
				i++
			}
		default:
			if startPath == "" && len(os.Args[i]) > 0 && os.Args[i][0] != '-' {
				startPath = os.Args[i]
			}
		}
	}
	s := newUIServer()
	s.onQuit = func() { time.Sleep(150 * time.Millisecond); os.Exit(0) }
	addr := "127.0.0.1:0"
	if port != "" {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	ln, e := net.Listen("tcp", addr)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", e)
		os.Exit(1)
	}
	link := "http://" + ln.Addr().String() + "/?t=" + s.token
	if startPath != "" {
		link += "&p=" + url.QueryEscape(startPath)
	}
	fmt.Println("Fawusk " + appVersion + " (Linux local interface)")
	fmt.Println("Open in browser: " + link)
	fmt.Println("Press Ctrl+C to stop.")
	if settingsErr != nil {
		fmt.Fprintln(os.Stderr, "Fawusk settings:", settingsErr)
	}
	if !noBrowser {
		go openBrowser(link)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		os.Exit(0)
	}()
	if e := s.serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "Fawusk:", e)
		os.Exit(1)
	}
}

func openBrowser(url string) {
	for _, cmd := range [][]string{{"xdg-open", url}, {"gio", "open", url}, {"sensible-browser", url}} {
		path, e := exec.LookPath(cmd[0])
		if e != nil {
			continue
		}
		c := exec.Command(path, cmd[1:]...)
		if e := c.Start(); e == nil {
			_ = c.Process.Release()
			return
		}
	}
}
