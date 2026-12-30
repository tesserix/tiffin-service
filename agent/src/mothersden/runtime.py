"""IAM-only Lambda entrypoint. Credentials stay request-local."""

import asyncio
import json
from typing import Any

import httpx
from pydantic import BaseModel, ConfigDict, Field, SecretStr

from .app import Brief, GatewaySecrets, generate

HOST = "https://agentgateway.tesserix.app"
MODELS = {"vertex-chat", "bedrock-chat", "mothersden-openai", "mothersden-claude"}


class Invocation(BaseModel):
    model_config = ConfigDict(extra="forbid", hide_input_in_errors=True)
    model: str
    token: SecretStr = Field(min_length=1, max_length=16384)
    input: Brief


class SoloTransport(httpx.AsyncHTTPTransport):
    """Translate ADK structured completion requests into Solo's text-only dialect."""

    def __init__(self, model: str) -> None:
        super().__init__(retries=0)
        self.model = model
        self.remaining = 2

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        if request.method != "POST" or str(request.url) != HOST + "/v1/chat/completions" or self.remaining <= 0:
            raise ValueError("Unexpected model request")
        self.remaining -= 1
        body = json.loads(request.content)
        messages = body["messages"]
        if body["model"] != self.model or [m["role"] for m in messages] != ["system", "user"]:
            raise ValueError("Unexpected prompt")
        schema = body.get("response_format", {}).get("json_schema", {}).get("schema")
        if schema:
            messages[0]["content"] += "\nReturn JSON only matching " + json.dumps(schema, separators=(",", ":"))
        payload = {"model": self.model, "messages": messages, "max_tokens": 800}
        if len(json.dumps(payload, ensure_ascii=False).encode()) > 24576:
            raise ValueError("Prompt too large")
        bounded = httpx.Request("POST", request.url, json=payload, extensions=request.extensions,
                                headers={"authorization": request.headers["authorization"]})
        return await super().handle_async_request(bounded)


async def run(event: dict[str, Any]) -> dict[str, Any]:
    job = Invocation.model_validate(event)
    if job.model not in MODELS:
        raise ValueError("Unsupported model")
    result = await generate(job.input, HOST, job.model, GatewaySecrets(job.token.get_secret_value()),
                            SoloTransport(job.model))
    return result.model_dump()


def handler(event: dict[str, Any], context: Any) -> dict[str, Any]:
    try:
        return asyncio.run(run(event))
    except Exception:
        # Never log the request, bearer, prompt, validation input or raw upstream response.
        return {"error": "Draft unavailable"}
