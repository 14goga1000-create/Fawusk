#!/usr/bin/env python3
"""Security regression checks for the installer builders."""
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build_linux  # noqa: E402
import update_sums  # noqa: E402


class InstallerTemplateSecurityTest(unittest.TestCase):
    def test_run_header_quotes_uninstaller_paths(self):
        header = build_linux.RUN_HEADER
        self.assertIn('PREFIX=$Q_PREFIX', header)
        self.assertNotIn('PREFIX="$PREFIX"', header)
        self.assertIn('UNINSTALLER_V1', header)
        self.assertIn('mktemp "$PREFIX/.fawusk-uninstall.XXXXXX"', header)
        self.assertIn('if [ -L "$PREFIX" ]', header)
        self.assertIn('sh_quote', header)
        self.assertIn('desktop_escape', header)
        self.assertIn('install_file "$TMP/fawusk"', header)

    def test_run_header_escapes_runtime_paths(self):
        header = build_linux.RUN_HEADER
        self.assertIn(r'if [ -n "\$DESKTOP_LINK" ]', header)
        self.assertIn(r'readlink "\$LINK"', header)
        self.assertIn(r'gtk-update-icon-cache -q -t "\$ICON_DIR"', header)


class UpdateSumsSecurityTest(unittest.TestCase):
    def test_safe_artifact_name(self):
        for good in ['Fawusk-1.3.exe', 'Fawusk-1.3-linux-x64-installer.run',
                     'Fawusk-1.3-1.x86_64.rpm', 'Fawusk-cli-1.3.exe',
                     'Fawusk-1.3-drv+test.tar.gz']:
            self.assertTrue(update_sums.safe_artifact_name(good), good)
        for bad in ['', 'evil\nFawusk-1.3.exe', 'evil\\name.exe',
                    'Fawusk 1.3.exe', '../Fawusk-1.3.exe']:
            self.assertFalse(update_sums.safe_artifact_name(bad), repr(bad))

    def test_write_sums_ignores_bad_names_and_replaces_atomically(self):
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, 'Fawusk-1.3.exe'), 'wb') as f:
                f.write(b'payload')
            with open(os.path.join(d, 'Fawusk 1.3.exe'), 'wb') as f:
                f.write(b'ignored')
            lines = update_sums.write_sums(d)
            self.assertEqual(len(lines), 1)
            self.assertTrue(lines[0].endswith('  Fawusk-1.3.exe\n'))
            with open(os.path.join(d, 'SHA256SUMS.txt'), encoding='ascii') as f:
                self.assertEqual(f.read(), lines[0])
            leftovers = [n for n in os.listdir(d) if n.startswith('.SHA256SUMS.')]
            self.assertEqual(leftovers, [])


if __name__ == '__main__':
    unittest.main()
