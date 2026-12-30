"""Check the actual ADK filesystem, including Perl modules flagged by ECR."""

from pathlib import Path
import unittest


class RuntimeSurface(unittest.TestCase):
    def test_no_vulnerable_perl_loaders(self):
        for base in ("/usr", "/opt", "/app"):
            for module in ("Module/Load.pm", "CPAN/Meta/YAML.pm"):
                self.assertEqual(list(Path(base).rglob(module)), [], module)
