package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBeta6PublicTypes(t *testing.T) {
	fi := DetectFormat([]byte("FAWUSK\r\n\x05"))
	if fi.Kind != KindFAW5 || !fi.Archive || !fi.Container {
		t.Fatalf("DetectFormat FAW5 = %+v", fi)
	}
	specs := FormatSpecs()
	found := false
	for _, s := range specs {
		if s.Kind == KindFAW5 {
			found = s.Read && s.Write && s.Encryption && s.MultiVolume && s.Recovery
		}
	}
	if !found {
		t.Fatalf("FAW5 spec missing or incomplete: %+v", specs)
	}
	if len(Faw5DefaultOptions().Password) != 0 || Faw5DefaultOptions().Codec != Faw5CodecAuto {
		t.Fatalf("unexpected defaults")
	}
	if len(CodecCapabilities()) == 0 {
		t.Fatalf("no codec capabilities")
	}
}

func TestBeta6Faw5EngineAPI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "root")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello beta 6"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "b.bin"), bytes.Repeat([]byte("xyz"), 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := filepath.Join(dir, "out.faw5")
	opts := Faw5DefaultOptions()
	opts.RecoveryPercent = 5
	f, err := os.Create(arch)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Faw5Pack(f, []string{src}, opts)
	if err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if st.Files != 2 || st.RawBytes == 0 {
		t.Fatalf("stats = %+v", st)
	}
	a, err := Faw5Open(arch, Faw5OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !a.HasRecovery() {
		t.Fatalf("expected recovery")
	}
	if got := a.Entries(); len(got) != 4 {
		t.Fatalf("entries = %d", len(got))
	}
	rc, err := a.Open("root/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(rc); err != nil {
		t.Fatal(err)
	}
	rc.Close()
	if buf.String() != "hello beta 6" {
		t.Fatalf("content = %q", buf.String())
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	rs, err := Faw5RecoverFile(arch)
	if err != nil || rs.RepairedChunks != 0 {
		t.Fatalf("recover clean = %+v, %v", rs, err)
	}
	upd := arch + ".upd.faw5"
	out, err := os.Create(upd)
	if err != nil {
		t.Fatal(err)
	}
	ust, err := a.Update(out, []Faw5Change{{Kind: Faw5ChangeRename, Path: "root/a.txt", NewName: "root/c.txt"}}, Faw5UpdateOptions{})
	if err != nil {
		out.Close()
		t.Fatal(err)
	}
	out.Close()
	if ust.Stats.Files != 2 {
		t.Fatalf("update stats = %+v", ust)
	}
	if _, err := OpenFawArchive(arch); err == nil {
		t.Fatalf("opening FAW5 as FAWARC should fail")
	}
	if err := ValidateFawArchivePath("../escape"); err == nil {
		t.Fatalf("expected invalid path")
	}
	if Faw5IsVolumePath(arch) || Faw5VolumeCount(arch) != 0 {
		t.Fatalf("unexpected volume detection")
	}
	sub := filepath.Join(dir, "vol")
	vst, paths, err := Faw5PackVolumes(sub, []string{src}, Faw5Options{Codec: Faw5CodecStore, VolumeSize: 512})
	if err != nil || len(paths) < 2 || vst.Files != 2 {
		t.Fatalf("volumes = %d %+v %v", len(paths), vst, err)
	}
	if !Faw5IsVolumePath(paths[0]) || Faw5VolumeCount(sub) != len(paths) || len(Faw5VolumePaths(sub, len(paths))) != len(paths) {
		t.Fatalf("volume helpers mismatch")
	}
	va, err := Faw5Open(paths[0], Faw5OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	va.Close()
	if _, err := PlanFawArchive([]string{src}, FawArchiveOptions{}); err != nil {
		t.Fatalf("plan: %v", err)
	}
}
