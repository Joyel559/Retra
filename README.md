<h1 align="center">Retra full</h1>
<p align="center">A local-first Go CLI agent with retrieval, memory, and web intelligence.</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.21%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white">
  <img alt="Arch" src="https://img.shields.io/badge/Architecture-Modular-0F172A?style=for-the-badge">
  <img alt="Storage" src="https://img.shields.io/badge/Memory-SQLite-15803D?style=for-the-badge">
  <img alt="Search" src="https://img.shields.io/badge/Search-Multi--Source-F59E0B?style=for-the-badge">
</p>

## Overview
Retra full is a command-line AI assistant built in Go. It combines:
- conversation memory in SQLite
- multi-source retrieval (web + knowledge sources)
- ranking/compression for context quality
- LLM completion/streaming via an OpenAI-compatible endpoint

The codebase is structured so `cmd/*` stays thin and almost all behavior lives in `internal/*`.

## Design Colors
If you build a UI or terminal theme around this project, use this base palette:
- Primary: `#00ADD8` (Go blue)
- Secondary: `#0F172A` (slate)
- Accent: `#F59E0B` (search/ranking highlights)
- Success: `#15803D` (healthy services)
- Warning/Error: `#B91C1C`

## Architecture
```mermaid
flowchart LR
    U[User Input] --> CLI[cmd/agent]
    CLI --> RT[internal/agent Runtime]
    RT --> PL[Planner]
    RT --> TE[Tool Engine]
    TE --> SR[Search Orchestrator]
    SR --> RET[Retrievers]
    SR --> RK[Ranking + Compression]
    RT --> MEM[SQLite Memory]
    RT --> LLM[LLM Client]
    LLM --> API[OpenAI-compatible API]
    RT --> OUT[Response Stream]
```

## Project Layout
```text
cmd/
  agent/          # main interactive CLI
  nimcheck/       # endpoint health check
  memorypeek/     # inspect memory rows
internal/
  agent/          # runtime loop + planner
  tools/          # tool registry and execution
  search/         # orchestrator, parser, retrievers, ranking glue
  memory/sqlite/  # persistent conversation memory
  llm/nim/        # OpenAI-compatible LLM client
  config/         # config and env loading
  context/        # context builder
  prompt/         # prompt manager
  core/           # shared interfaces/types
pkg/
  logx/           # logging
  retry/          # retry helper
configs/
  config.example.json
data/
  .gitkeep        # runtime folder (db is ignored)
```

## Requirements
- Go `1.21+`
- Internet/network access for retrieval and LLM endpoint
- Valid API key for your configured model provider

## Setup
1. Copy env template:
```bash
cp .env.example .env
```
2. Edit `.env` and set your values.
3. Optional: copy `configs/config.example.json` and customize.

## Environment Variables
Create `.env` in project root with:
```env
NIM_ENDPOINT="https://integrate.api.nvidia.com/v1/chat/completions"
NIM_API_KEY="<YOUR_API_KEY>"
NIM_MODEL="kimi-k2.6"
NIM_TEMPERATURE="0"
NIM_MAX_TOKENS="1024"
NIM_STREAM="true"
```

Notes:
- `.env` is ignored by Git.
- Keep real keys only in local `.env`.
- `NIM_ENDPOINT` can point to any OpenAI-compatible chat-completions endpoint.

## Run
Main agent:
```bash
go run ./cmd/agent -config configs/config.example.json -session demo
```

One-shot prompt mode:
```bash
go run ./cmd/agent -config configs/config.example.json -session demo "latest rust memory optimizations"
```

NIM/endpoint health check:
```bash
go run ./cmd/nimcheck -url http://localhost:8000/v1/chat/completions
```

Inspect memory:
```bash
go run ./cmd/memorypeek -session demo -limit 20
```

Run tests:
```bash
go test ./...
```

Build binary:
```bash
go build ./cmd/agent
```

## Security Checklist Before Public Push
- `gitignore` includes `.env` and local database files.
- No real credentials committed.
- No runtime data (`data/*.db`) committed.
- Config example contains placeholders only.

## License
Add your preferred license file before publishing.
