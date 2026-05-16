# Contributing

## Writing contributing guidelines

Thank you for contributing to Kizuna.

The project accepts bug fixes, documentation improvements, tests, performance improvements, and operational hardening changes.

Before you start a large change, open an issue to describe the problem and proposed approach. This helps avoid duplicated work and design conflicts.

For code changes, keep patches focused. Include tests for behavior changes. Keep compatibility with Windows NCSI and NLA probe behavior unless the change is clearly documented as optional and configurable.

Use these local checks before opening a pull request.

```bash
go test ./...
go vet ./...
go build ./cmd/kizuna
```

When your change touches deployment files, describe how you validated the change.

Commit messages should be clear and short. Pull requests should explain what changed, why it changed, and how it was tested.

By contributing, you agree that your contributions are provided under the repository license.
