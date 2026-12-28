<div align="center">

#  FreeLLM

**Free and easy access to large language models for everyone.**

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Build](https://github.com/CezaryChodun/FreeLLM/actions/workflows/build.yml/badge.svg)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/build.yml)

---

*Providing access to AI by intelligently routing requests across free tiers of LLM providers.*

</div>

## ✨ What is FreeLLM?

FreeLLM is an open-source proxy that lets you use large language models **completely free** by leveraging the free tiers offered by various LLM providers. It tracks usage in real time and automatically routes requests to models that still have available quota — so you never hit a rate limit wall.

## 🔑 Key Features

- **Automatic model rotation** – Tracks token usage, requests per minute, and daily quotas. When one model's limits are reached, requests are seamlessly routed to the next available model.
- **OpenAI-compatible API** – FreeLLM exposes standard OpenAI-compatible endpoints. Any tool, library, or agent that speaks the OpenAI API can connect directly.
- **Coding agent ready** – Works out of the box with coding agents like [PI](https://github.com/pi). PI is the recommended agent, but any OpenAI-compatible client will work.
- **Multi-provider support** – Configure multiple LLM providers and models. FreeLLM maximizes your combined free-tier capacity.

## 📋 Available Models

| Provider | Model | Tokens/min | Requests/min | Requests/day | Status |
|----------|-------|-----------|--------------|--------------|--------|
| Gemini | gemini-2.5-flash | 250,000 | 5 | 20 | [![gemini-2.5-flash](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemini-2.5-flash.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemini-3-flash | 250,000 | 5 | 20 | [![gemini-3-flash](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemini-3-flash.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemini-3.5-flash | 250,000 | 5 | 20 | [![gemini-3.5-flash](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemini-3.5-flash.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemini-3.1-flash-lite | 250,000 | 15 | 500 | [![gemini-3.1-flash-lite](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemini-3.1-flash-lite.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemini-2.5-flash-lite | 250,000 | 10 | 20 | [![gemini-2.5-flash-lite](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemini-2.5-flash-lite.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemma-4-26b | unlimited | 15 | 1,500 | [![gemma-4-26b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemma-4-26b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Gemini | gemma-4-31b | unlimited | 15 | 1,500 | [![gemma-4-31b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/gemini/gemma-4-31b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | allam-2-7b | 6,000 | 10 | 100 | [![allam-2-7b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/allam-2-7b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | meta-llama/llama-prompt-guard-2-22m | 15,000 | 10 | 100 | [![meta-llama/llama-prompt-guard-2-22m](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/meta-llama_llama-prompt-guard-2-22m.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | meta-llama/llama-prompt-guard-2-86m | 15,000 | 10 | 100 | [![meta-llama/llama-prompt-guard-2-86m](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/meta-llama_llama-prompt-guard-2-86m.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | openai/gpt-oss-120b | 8,000 | 10 | 100 | [![openai/gpt-oss-120b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/openai_gpt-oss-120b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | openai/gpt-oss-20b | 8,000 | 10 | 100 | [![openai/gpt-oss-20b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/openai_gpt-oss-20b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | openai/gpt-oss-safeguard-20b | 2,000 | 3 | 100 | [![openai/gpt-oss-safeguard-20b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/openai_gpt-oss-safeguard-20b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |
| Groq | qwen/qwen3.8-27b | 8,000 | 10 | 100 | [![qwen/qwen3.8-27b](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/CezaryChodun/FreeLLM/badges/models/groq/qwen_qwen3.8-27b.json)](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) |

**Combined capacity:** 1,312,000 tokens/min • 133 requests/min • 4,280 requests/day

> Model availability badges are updated daily by the [Model Integration](https://github.com/CezaryChodun/FreeLLM/actions/workflows/integration.yml) workflow.


## 🐳 Quick Start with Docker

The fastest way to get FreeLLM running is with the pre-built Docker image from [Docker Hub](https://hub.docker.com/repository/docker/cezarychodun/freellm/general).

#### Download necessary files and move to the FreeLLM directory
```bash
curl -L https://github.com/CezaryChodun/FreeLLM/archive/refs/heads/main.zip -o /tmp/freellm.zip && \
    unzip /tmp/freellm.zip 'FreeLLM-main/examples/docker-compose/*' -d /tmp/freellm_extract && \
    cp -r /tmp/freellm_extract/FreeLLM-main/examples/docker-compose FreeLLM && \
    rm -rf /tmp/freellm.zip /tmp/freellm_extract

cd FreeLLM
```

#### Configure your environment
```bash
cp .env.example .env
```

#### Add your free API keys to `.env` file and set passwords

- Set `LITELLM_SALT_KEY`, `LITELLM_MASTER_KEY`, `LITELLM_DB_PASSWORD`, and API keys:
- [Gemini API key](https://aistudio.google.com/api-keys)
- [Groq API key](https://console.groq.com/keys)

> **Important!** Use only free API keys for LLM access. While FreeLLM keeps track of usage you might incure cost if your key is assigned to a paid plan.

#### Run docker compose
```bash
# Start all services
docker compose up -d
```

FreeLLM will be available at `http://localhost:3000`. Point any OpenAI-compatible client at this URL.


> **Note:**
> - FreeLLM doesn't store or use your keys. They are used by LiteLLM under the hood
> - For non-local deployments, change the default database password in `docker-compose.yml` to a strong, unique password.

### What's included

The example spins up four containers:
- **freellm** – the proxy (port 3000)
- **litellm** – LLM gateway (port 4000)
- **postgres** – usage tracking database
- **prometheus** – metrics collection (port 9090)

### Customization

- **Choose models** – edit `config.yml`
- **Adjust rate limits** – edit `defaults/gemini.yml`
- **Add providers** – add new entries to `litellm-config.yaml`, `config.yml`, and corresponding defaults

### Environment Variables

All sensitive configuration is provided via `.env`. Copy `.env.example` and fill in your values:

| Variable | Description |
|----------|-------------|
| `LITELLM_MASTER_KEY` | Admin key for LiteLLM API access |
| `LITELLM_SALT_KEY` | Encryption key for stored API keys |
| `LITELLM_DB_PASSWORD` | Password for the LiteLLM PostgreSQL user |
| `GEMINI_API_KEY` | Your Google AI API key for Gemini/Gemma models |
| `GEMINI_API_BASE` | Google AI API base URL |
| `GROQ_API_KEY` | Your Groq API key for Groq models |
| `GROQ_API_BASE` | Groq OpenAI-compatible API base URL |
| `APP_PORT` | Port the FreeLLM proxy listens on (default `3000`) |
| `LITELLM_URL` | LiteLLM gateway URL used for upstream requests (default `http://localhost:4000`) |
| `DB_HOST` | PostgreSQL host (default `127.0.0.1`) |
| `DB_PORT` | PostgreSQL port (default `7432`) |
| `DB_USER` | PostgreSQL user (default `guest`) |
| `DB_PASSWORD` | PostgreSQL password |
| `DB_NAME` | PostgreSQL database name (default `freellm`) |

## ⚙️ Configuration

Models are defined in `config.yml` with a `provider/model` format:

```yaml
models:
  - model: gemini/gemini-2.5-flash
  - model: gemini/gemma-3-27b-it
```

Rate limits for each provider are stored in the `defaults/` directory:

```yaml
# defaults/gemini.yml
- name: gemini-2.5-flash
  TPM: 250000
  RPM: 5
  RPD: 20
```

FreeLLM loads these at startup, populates the rate limits database, and begins routing immediately.


## 🗂️ Model Groups

Model groups let you organize models into named sets and route requests to a specific subset of your configured models. When a client sends a request with a group name as the `model` field, FreeLLM only considers models within that group for routing. If no matching group is found, all models are considered.

### Defining Model Groups

Add a `model_groups` section to your `config.yml`. Each group has a name and a list of models (using the same `provider/model` format):

```yaml
models:
  - model: gemini/gemini-2.5-flash
  - model: gemini/gemini-3-flash
  - model: gemini/gemini-3.1-flash-lite
  - model: gemini/gemma-4-26b
  - model: groq/openai/gpt-oss-120b

model_groups:
  - name: flash
    models:
      - gemini/gemini-2.5-flash
      - gemini/gemini-3-flash
      - gemini/gemini-3.1-flash-lite
  - name: large
    models:
      - gemini/gemma-4-26b
      - groq/openai/gpt-oss-120b
```

Models referenced in a group must also be listed in the top-level `models` section.

### Using Model Groups

Set the `model` field in your API request to the group name. FreeLLM will select the best available model within that group:

```bash
curl http://localhost:3000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "flash",
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

The `/v1/models` endpoint lists all available groups alongside a special `all` entry that routes across every configured model:

```bash
curl http://localhost:3000/v1/models
```


## 🔀 Model Routing

Within a group (or across all models when no group is specified), FreeLLM routes each request to the model that is **furthest from hitting its rate limits**.

### How it works

1. **Compute utilization per metric** – For each candidate model, FreeLLM calculates the current usage as a percentage of the configured limit for each metric (tokens/min, requests/min, requests/day).
2. **Most constrained metric wins** – The highest utilization percentage across all metrics becomes the model's overall utilization score. This means a model that is close to exhausting *any single* limit is considered highly utilized, even if other metrics have plenty of headroom.
3. **Pick the least utilized model** – The model with the lowest utilization score is selected, spreading load evenly across available capacity.
4. **Exhausted models are excluded** – Any model that has fully reached its limit on any metric is removed from consideration entirely.

### Example

Given two models in a group:

| Model | Tokens/min used | Tokens/min limit | RPM used | RPM limit | RPD used | RPD limit |
|-------|----------------|-----------------|----------|-----------|----------|-----------|
| gemini-2.5-flash | 50,000 | 250,000 (20%) | 3 | 5 (60%) | 10 | 20 (50%) |
| gemini-3-flash | 100,000 | 250,000 (40%) | 1 | 5 (20%) | 5 | 20 (25%) |

- **gemini-2.5-flash** utilization = max(20%, 60%, 50%) = **60%**
- **gemini-3-flash** utilization = max(40%, 20%, 25%) = **40%**

FreeLLM routes the request to **gemini-3-flash** because it has the lower utilization score.


## 🏗️ Architecture

FreeLLM sits as a proxy layer on top of [LiteLLM](https://github.com/BerriAI/litellm). LiteLLM handles the connection management and provider-specific API translations. FreeLLM adds:

- **Usage tracking** – Persists per-model token and request counters in PostgreSQL
- **Rate limit awareness** – Compares real-time usage against configured quotas
- **Intelligent routing** – Model selection filtered to only models with remaining capacity


## 📄 License

This project is licensed under the GNU General Public License v3.0 — see the [LICENSE](LICENSE) file for details. [Learn more about GPL v3.0](https://www.gnu.org/licenses/gpl-3.0.en.html).

