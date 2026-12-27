package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"engine/v2"
)

func usage() {
	fmt.Fprintf(os.Stderr, `lawo %s — standalone Fawusk Engine prototype (not integrated)

Usage:
  lawo compress [-level fast|balanced|best] [-block bytes] [-workers n] <input> <output>
  lawo decompress <input> <output>
  lawo list <archive>
  lawo verify <archive>
  lawo version

`, engine.Version)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "compress", "c":
		err = cmdCompress(os.Args[2:])
	case "decompress", "d":
		err = cmdDecompress(os.Args[2:])
	case "list", "l":
		err = cmdList(os.Args[2:])
	case "verify", "v":
		err = cmdVerify(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println("engine", engine.Version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lawo:", err)
		os.Exit(1)
	}
}

func parseLevel(s string) (engine.Level, error) {
	switch strings.ToLower(s) {
	case "fast":
		return engine.LevelFast, nil
	case "balanced", "":
		return engine.LevelBalanced, nil
	case "best":
		return engine.LevelBest, nil
	default:
		return 0, fmt.Errorf("unknown level %q (fast|balanced|best)", s)
	}
}

func cmdCompress(args []string) error {
	fs := flag.NewFlagSet("compress", flag.ContinueOnError)
	levelStr := fs.String("level", "balanced", "fast|balanced|best")
	block := fs.Int("block", 0, "block size in bytes (default 1 MiB)")
	workers := fs.Int("workers", 0, "compression workers (0 = auto)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: lawo compress [flags] <input> <output>")
	}
	level, err := parseLevel(*levelStr)
	if err != nil {
		return err
	}
	in, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer in.Close()
	if st, err := in.Stat(); err == nil && st.IsDir() {
		return errors.New("input must be a regular file")
	}
	out, err := os.Create(fs.Arg(1))
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			_ = os.Remove(fs.Arg(1))
		}
	}()
	opts := engine.Options{BlockSize: *block, Workers: *workers, Level: level}
	if err := engine.Compress(out, in, opts); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	inInfo, _ := in.Stat()
	outInfo, _ := os.Stat(fs.Arg(1))
	if inInfo != nil && outInfo != nil {
		ratio := 0.0
		if inInfo.Size() > 0 {
			ratio = float64(outInfo.Size()) * 100 / float64(inInfo.Size())
		}
		fmt.Printf("compressed %s -> %s: %d -> %d bytes (%.2f%%)\n", fs.Arg(0), fs.Arg(1), inInfo.Size(), outInfo.Size(), ratio)
	}
	return nil
}

func cmdDecompress(args []string) error {
	fs := flag.NewFlagSet("decompress", flag.ContinueOnError)
	workers := fs.Int("workers", 0, "parallel decode workers (0 = auto)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: lawo decompress [-workers N] <input> <output>")
	}
	in, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(fs.Arg(1))
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			_ = os.Remove(fs.Arg(1))
		}
	}()
	if st, stErr := in.Stat(); stErr == nil && st.Mode().IsRegular() {
		idx, err := engine.OpenIndexed(in, st.Size())
		if err != nil {
			return err
		}
		if _, err := idx.ReadAllParallel(out, *workers); err != nil {
			return err
		}
	} else if err := engine.Decompress(out, in); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	if st, err := os.Stat(fs.Arg(1)); err == nil {
		fmt.Printf("decompressed %s -> %s: %d bytes verified\n", fs.Arg(0), fs.Arg(1), st.Size())
	}
	return nil
}

func openIndexed(path string) (*engine.Indexed, *os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	idx, err := engine.OpenIndexed(f, st.Size())
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return idx, f, nil
}

func cmdList(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: lawo list <archive>")
	}
	idx, f, err := openIndexed(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	blocks := idx.Blocks()
	var stored uint64
	fe1Blocks := 0
	for _, b := range blocks {
		stored += uint64(b.CompLen)
		if b.Codec == engine.CodecFE1 {
			fe1Blocks++
		}
	}
	size := idx.Size()
	ratio := 0.0
	if idx.TotalRaw() > 0 {
		ratio = float64(size) * 100 / float64(idx.TotalRaw())
	}
	fmt.Printf("format: FAWENG01 (lawo %s)\n", engine.Version)
	fmt.Printf("block size: %d, level: %s, workers-independent deterministic output\n", idx.BlockSize(), idx.Level())
	fmt.Printf("blocks: %d (%d FE1, %d raw), raw: %d bytes, archive: %d bytes, payload: %d bytes, ratio: %.2f%%\n",
		len(blocks), fe1Blocks, len(blocks)-fe1Blocks, idx.TotalRaw(), size, stored, ratio)
	fmt.Printf("raw sha256: %x\n", idx.SHA256())
	limit := len(blocks)
	if limit > 24 {
		limit = 24
	}
	for i := 0; i < limit; i++ {
		b := blocks[i]
		codec := "raw"
		if b.Codec == engine.CodecFE1 {
			codec = "fe1"
		}
		fmt.Printf("  #%d off=%d raw=%d comp=%d codec=%s crc32=%08x\n", i, b.Offset, b.RawLen, b.CompLen, codec, b.CRC32)
	}
	if limit < len(blocks) {
		fmt.Printf("  ... (%d more blocks)\n", len(blocks)-limit)
	}
	return nil
}

func cmdVerify(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: lawo verify <archive>")
	}
	idx, f, err := openIndexed(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	if err := idx.VerifyParallel(0); err != nil {
		return err
	}
	fmt.Printf("OK %s: %d bytes, %d blocks, sha256 %x\n", filepath.Clean(args[0]), idx.TotalRaw(), idx.BlockCount(), idx.SHA256())
	return nil
}
