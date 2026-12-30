FROM ghcr.io/astral-sh/uv:0.12.5@sha256:e85be844203885286c60ffad8a858d48afb6c5a5c237ca0e67f12e74b8f174b1 AS uv
FROM ghcr.io/tesserix/base-python-adk-3.14:20261221@sha256:e568af865b7213021532c1ed03f9ffc49a83ff5668e9d38a6f5f851cd96d6f6f
USER root
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get -y --no-install-recommends upgrade && rm -rf /var/lib/apt/lists/*
RUN --mount=from=uv,source=/uv,target=/bin/uv uv pip install --python /opt/adk-venv/bin/python --no-cache 'fastapi>=0.116,<1' 'uvicorn>=0.35,<1' 'awslambdaric>=3,<5' && uv pip check --python /opt/adk-venv/bin/python
USER 10001:10001
WORKDIR /app
ENV PYTHONPATH=/app/src PYTHONDONTWRITEBYTECODE=1
COPY src ./src
ENTRYPOINT ["/opt/adk-venv/bin/python","-m","uvicorn","mothersden.app:app","--host","0.0.0.0","--port","8080","--no-access-log"]
