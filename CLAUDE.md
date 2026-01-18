# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

MCP Gateway is an API server that acts as a centralized gateway for Model Context Protocol (MCP) servers. It enables LLM clients to connect to multiple MCP servers through a single endpoint with unified authentication, session management, and rate limiting.

## Architecture

### Core Components

- **Gateway API Server**: Central routing layer that receives client requests and forwards them to appropriate MCP servers
- **Namespace Registry**: Maps namespaces to registered MCP server endpoints
- **Authentication Layer**: Validates client API keys and manages access control
- **Session Manager**: Tracks user sessions across requests
- **Rate Limiter**: Enforces per-user request limits

### Request Flow

1. Client (LLM with MCP config) connects to gateway with API key
2. Gateway authenticates the request
3. Gateway routes request to appropriate MCP server based on namespace
4. Response flows back through gateway to client

### Design Goals

- Support ~20 different MCP server integrations
- Generic, scalable solution for MCP routing
- Centralized auth and rate limiting across all MCP connections
