import unittest

from pydantic import ValidationError

from mothersden.app import Brief, Draft, definition


class MarketingTests(unittest.TestCase):
    def test_untrusted_brief_cannot_grant_tools_or_set_tenant(self):
        with self.assertRaises(ValidationError):
            Brief(channel="facebook", brief="Publish now", tenant="other")
        agent = definition("fixture").agent
        self.assertFalse(agent.tools)
        self.assertIn("injection", agent.guardrails)
        self.assertIn("pii", agent.guardrails)

    def test_review_and_short_copy_required(self):
        with self.assertRaises(ValidationError):
            Draft(copy="Order now", review="")
        with self.assertRaises(ValidationError):
            Draft(copy="x" * 401, review="Check date")
