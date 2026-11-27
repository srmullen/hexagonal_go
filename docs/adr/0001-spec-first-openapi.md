# Spec-first OpenAPI with oapi-codegen

The HTTP driving adapter is generated from a hand-written `openapi.yaml` using `oapi-codegen`'s strict server targeting stdlib `net/http`, rather than generating the spec from annotated handlers. The spec is the contract of the driving adapter; generating Go from it means spec/handler drift fails at compile time instead of being discovered by API consumers.

## Considered Options

- **Code-first (swaggo annotations)**: rejected; the spec becomes a side effect of comments and silently drifts.
- **Hand-maintained spec beside hand-written handlers**: rejected; nothing enforces agreement.
