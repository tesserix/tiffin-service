import json
import unittest
from unittest.mock import patch

import httpx


class RuntimeContract(unittest.IsolatedAsyncioTestCase):
    async def test_real_adk_calls_only_bounded_solo_routes(self):
        from mothersden.runtime import run

        seen = []
        async def respond(client, request, **kwargs):
            self.assertEqual(str(request.url), "https://agentgateway.tesserix.app/v1/chat/completions")
            body = json.loads(request.content)
            self.assertEqual(request.headers["Authorization"], "Bearer fixture")
            self.assertEqual([m["role"] for m in body["messages"]], ["system", "user"])
            self.assertLessEqual(body["max_tokens"], 800)
            self.assertFalse(body.keys() - {"messages", "max_tokens", "model", "temperature", "stream"})
            seen.append(body["model"])
            data = ({"hook_a": "Dinner for two?", "hook_b": "Busy evening?", "body": "View our menu at https://mothersden.fe3dr.com/"}
                    if len(seen) % 2 else {"scores": [2]*5, "blockers": [], "edit": "Check dates."})
            return httpx.Response(200, request=request, json={
                "id": "test", "object": "chat.completion", "created": 0, "model": body["model"],
                "choices": [{"index": 0, "message": {"role": "assistant", "content": json.dumps(data)}, "finish_reason": "stop"}],
                "usage": {"prompt_tokens": 100, "completion_tokens": 32, "total_tokens": 132},
            })

        with patch.object(httpx.AsyncHTTPTransport, "handle_async_request", respond):
            for model in ("vertex-chat", "bedrock-chat", "mothersden-openai", "mothersden-claude"):
                result = await run({"model": model, "token": "fixture", "input": {"channel":"whatsapp","brief":"Dinner ideas for two"}})
                self.assertIn("Dinner for two?", result["copy"])
                self.assertFalse(result["held"])
                self.assertEqual(seen[-2:], [model, model])
        self.assertEqual(len(seen), 8)

    async def test_client_cannot_override_endpoint_or_model(self):
        from mothersden.runtime import run
        for extra in ({"url":"https://other.invalid"}, {"model":"unknown"}, {"token":""}):
            with self.assertRaises(ValueError):
                await run({"model":"vertex-chat","token":"fixture","input":{"channel":"whatsapp","brief":"Lunch"}, **extra})
