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


class DraftContract(unittest.IsolatedAsyncioTestCase):
    async def test_gateway_and_two_isolated_passes(self):
        from types import SimpleNamespace
        from unittest.mock import AsyncMock, patch
        from mothersden.app import AgentRunner, draft

        def completed(output):
            return SimpleNamespace(state=SimpleNamespace(value="completed"), output=output)

        config = {
            "MOTHERSDEN_SOLO_URL": "https://gateway.example.test/v1",
            "MOTHERSDEN_SOLO_HOST": "gateway.example.test",
            "MOTHERSDEN_SOLO_MODEL": "fixture",
            "MOTHERSDEN_SOLO_KEY": "fixture",
        }
        responses = [
            completed({"hook_a": "Home late?", "hook_b": "Plan dinner.", "body": "View the menu."}),
            completed({"scores": [2, 2, 2, 2, 1], "blockers": [], "edit": "Check link"}),
        ]
        run = AsyncMock(side_effect=responses)
        with patch.dict("os.environ", config), patch.object(AgentRunner, "run", run):
            result = await draft(Brief(channel="whatsapp", brief="Promote dinner"))
        self.assertFalse(result.held)
        self.assertEqual(run.await_count, 2)
        first, second = run.await_args_list
        self.assertEqual(first.kwargs["tenant"], "mothersden")
        self.assertNotEqual(first.kwargs["run_id"], second.kwargs["run_id"])
        self.assertIn("Plan dinner.", second.args[1])


class AudienceTests(unittest.TestCase):
    def test_primary_and_secondary_audiences(self):
        guidance = definition("fixture").agent.instructions.lower()
        for term in ("meals for one", "working couples", "students", "partnership"):
            self.assertIn(term, guidance)


class GatewayIdentityTests(unittest.TestCase):
    def test_projected_token_rotation_and_no_downgrade(self):
        from pathlib import Path
        from tempfile import TemporaryDirectory
        from unittest.mock import patch

        from mothersden.app import GatewaySecrets

        with TemporaryDirectory() as directory:
            path = Path(directory) / "identity"
            with patch.dict("os.environ", {"MOTHERSDEN_SOLO_TOKEN_FILE": str(path),
                                           "MOTHERSDEN_SOLO_KEY": "unused"}):
                self.assertIsNone(GatewaySecrets.load())
                for value in ("first.example.token", "second.example.token"):
                    path.write_text(value + "\n")
                    source = GatewaySecrets.load()
                    self.assertIsNotNone(source)
                    self.assertEqual(source.secret("MOTHERSDEN_SOLO_KEY"), value)
                    self.assertIsNone(source.secret("another"))
                for invalid in ("", "two\nlines", "x" * 16385):
                    path.write_text(invalid)
                    self.assertIsNone(GatewaySecrets.load())


class FinishedCaptionReview(unittest.IsolatedAsyncioTestCase):
    async def test_reviews_original_without_a_writer_pass(self):
        from types import SimpleNamespace
        from unittest.mock import AsyncMock, patch
        from mothersden.app import AgentRunner, draft

        caption = "Monday dinner for two. Order at https://mothersden.fe3dr.com/"
        response = SimpleNamespace(state=SimpleNamespace(value="completed"), output={
            "scores": [1, 1, 1, 2, 1], "blockers": ["Check date"], "edit": "Use the menu date",
        })
        run = AsyncMock(return_value=response)
        config = {"MOTHERSDEN_SOLO_URL": "https://gateway.example.test/v1",
                  "MOTHERSDEN_SOLO_HOST": "gateway.example.test",
                  "MOTHERSDEN_SOLO_MODEL": "fixture", "MOTHERSDEN_SOLO_KEY": "fixture"}
        with patch.dict("os.environ", config), patch.object(AgentRunner, "run", run):
            result = await draft(Brief(channel="whatsapp", brief="Meal for two", caption=caption))
        self.assertEqual(run.await_count, 1)
        self.assertIn(caption, run.await_args.args[1])
        self.assertEqual(result.copy, caption)
        self.assertTrue(result.held)
        self.assertIn("Use the menu date", result.review)
