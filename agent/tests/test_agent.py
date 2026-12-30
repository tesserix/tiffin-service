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

    def test_review_keeps_hooks_separate_and_holds_unverified_claims(self):
        from mothersden.app import Assessment, Proposal, assemble
        proposal = Proposal(hook_a="Home late?", hook_b="Plan dinner.", body="View our menu.")
        review = Assessment(scores=[2, 2, 1, 2, 2], blockers=["Check date"], edit="Verify the menu")
        result = assemble(proposal, review)
        self.assertEqual(result.copy, "Home late?\nView our menu.")
        self.assertEqual(result.alternative, "Plan dinner.\nView our menu.")
        self.assertIn("Check date", result.review)
        self.assertTrue(result.held)
        self.assertIn("western Melbourne", definition("fixture").agent.instructions)
        self.assertIn("Review independently", definition("fixture", review=True).agent.instructions)
