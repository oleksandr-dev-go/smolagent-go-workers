# Smolagent Go Dynamic Workers Pattern

A high-performance architectural pattern for building self-evolving microservices and agent-driven dynamic execution loops in Go.

## 🏗️ Architecture Overview

Traditional AI agent frameworks often execute generated code dynamically within the core application, introducing security risks, high latency, and stability issues. 

This pattern separates execution into two phases:
1. **Cold Phase (Synthesis):** When a unique, recurring task arrives, the LLM analyzes the case, generates a specialized microservice/worker, and registers it.
2. **Hot Phase (Execution):** The core application remains completely unchanged (`Zero Core Impact`). Subsequent requests bypass the core reasoning engine and route directly to the specialized microservice via a dynamic routing table.

## 🚀 Getting Started

```bash
git clone [https://github.com/oleksandr-dev-go/smolagent-go-workers.git](https://github.com/oleksandr-dev-go/smolagent-go-workers.git)
cd smolagent-go-workers
go mod init smolagent-go-workers
go run cmd/main.go