# MCP Gateway Differentiator Analysis

## Current Landscape Summary

| Solution | Stars | Approach | Pain Points |
|----------|-------|----------|-------------|
| **Envoy AI Gateway** | ~15k+ | K8s + C++ + Go proxy | Heavy setup, requires SDS, K8s-centric |
| **IBM ContextForge** | 3.1k | Python + FastAPI, 33 ADRs | Feature bloat, "vibe coded", active bugs |
| **Docker MCP Gateway** | N/A | Container-per-server | Requires Docker, limited policy/observability |
| **Lasso** | ~2k | Security-focused proxy | Narrow focus on guardrails |
| **LiteLLM** | ~15k+ | LLM proxy with MCP bolted on | MCP is secondary, not core |

## Identified Gaps in the Ecosystem

### Gap 1: Tool-Level Authorization
> "The standard MCP protocol doesn't provide a mechanism for filtering which tools are visible based on user identity. An agent sees all available tools, even if the user isn't authorized to use some of them."

**No gateway solves this well.** ContextForge has RBAC but it's coarse-grained.

### Gap 2: Lightweight Single-Binary Deployment
- Envoy: Requires K8s, SDS provider, multiple components
- ContextForge: Python + Redis + PostgreSQL + many dependencies
- Docker Gateway: Requires Docker daemon

**No Go-based, single-binary option exists.**

### Gap 3: Hybrid Credential Management
> "Not all MCP servers support OAuth2. Many require PATs or API keys. Managing these credentials securely while still using OAuth2 for user authentication creates an integration challenge."

**Current solutions handle this awkwardly** with per-server config scattered across YAML files.

### Gap 4: Cost/Quota Control
> "AI agents can inadvertently consume huge numbers of LLM tokens or API calls if workflows loop. Without controls, finance teams can face surprise overages."

**No gateway has first-class cost/budget controls per user or namespace.**

### Gap 5: Zero-Config Local Development
Docker Gateway is close but requires Docker. Others require significant setup.

**No truly zero-config option for local dev.**

---

## Potential Differentiators for Your Gateway

### Option A: "The Lightweight One" 🎯 RECOMMENDED
**Single-binary Go gateway with minimal dependencies**

```
Tagline: "MCP Gateway that deploys in seconds, not hours"

Key differentiators:
- Single Go binary, no external dependencies for basic use
- Optional Redis/Postgres for persistence (but works without)
- Embedded SQLite for config storage
- Works standalone, in Docker, or K8s
- Config via single YAML or environment variables
```

**Why this wins**: Everyone complains about Envoy's complexity and ContextForge's "everything but the kitchen sink" approach. A focused, minimal gateway fills a real gap.

**Target users**: Small teams, startups, developers who want to get started in < 5 minutes.

---

### Option B: "The Secure One"
**Fine-grained tool-level authorization**

```
Tagline: "The only MCP gateway with per-tool, per-user access control"

Key differentiators:
- Policy engine that filters tool visibility per user
- Users only see tools they're authorized to use
- Namespace + tool + action level permissions
- Audit log of all tool invocations with user context
```

**Why this wins**: Security teams hate that agents can see all tools. This is a unique value prop.

**Target users**: Enterprises, regulated industries, security-conscious teams.

---

### Option C: "The Cost-Aware One"
**Built-in quota and cost management**

```
Tagline: "MCP Gateway with budget guardrails built-in"

Key differentiators:
- Per-user/namespace request quotas
- Cost tracking per tool invocation
- Budget alerts and circuit breakers
- Prevent runaway agent costs
```

**Why this wins**: Finance teams are increasingly concerned about AI costs. No gateway addresses this.

**Target users**: Teams with budget constraints, enterprises needing cost visibility.

---

### Option D: "The OpenAI-Compatible One"
**Expose MCP tools via OpenAI function-calling API**

```
Tagline: "Use MCP tools with any OpenAI-compatible client"

Key differentiators:
- OpenAI API format in, MCP protocol out
- Works with existing OpenAI tooling
- No client-side MCP implementation needed
- Drop-in replacement for OpenAI function calling
```

**Why this wins**: MCP Bridge does this but isn't a full gateway. Combining gateway + OpenAI compatibility is unique.

**Target users**: Teams already using OpenAI ecosystem, gradual MCP adopters.

---

## Recommended Strategy: Combine A + B

**Build a lightweight Go gateway with fine-grained authorization**

```
                    ┌─────────────────────────────────────┐
                    │       mcp-gateway (Go binary)       │
                    │                                     │
 ┌──────────┐       │  ┌─────────┐    ┌──────────────┐   │
 │  Client  │──────▶│  │  Auth   │───▶│ Policy Engine│   │
 │ (API Key)│       │  │  Layer  │    │ (Tool Filter)│   │
 └──────────┘       │  └─────────┘    └──────────────┘   │
                    │        │               │           │
                    │        ▼               ▼           │
                    │  ┌─────────────────────────────┐   │
                    │  │     Namespace Router        │   │
                    │  └─────────────────────────────┘   │
                    │        │         │         │       │
                    └────────┼─────────┼─────────┼───────┘
                             ▼         ▼         ▼
                        ┌────────┐ ┌────────┐ ┌────────┐
                        │ MCP-1  │ │ MCP-2  │ │ MCP-N  │
                        └────────┘ └────────┘ └────────┘
```

**Why this combination**:
1. Lightweight deployment differentiates from Envoy and ContextForge
2. Tool-level auth is genuinely unique in the ecosystem
3. Go gives you performance without Rust's learning curve
4. Single binary appeals to the "just want it to work" crowd

---

## Sources

- [IBM ContextForge GitHub](https://github.com/IBM/mcp-context-forge) - 3.1k stars, 33 ADRs
- [ContextForge ADRs](https://ibm.github.io/mcp-context-forge/architecture/adr/)
- [Docker MCP Gateway](https://docs.docker.com/ai/mcp-catalog-and-toolkit/mcp-gateway/)
- [Red Hat - Auth Challenges](https://developers.redhat.com/articles/2025/12/12/advanced-authentication-authorization-mcp-gateway)
- [Envoy AI Gateway MCP](https://aigateway.envoyproxy.io/blog/mcp-implementation/)
- [MCP Server vs Gateway Comparison](https://skywork.ai/blog/mcp-server-vs-mcp-gateway-comparison-2025/)
