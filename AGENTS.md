# CMDR Agent Instructions

- After every Go code change, format the changed Go files.
- Before finishing a task, run tests appropriate to the scope of the change.
- At the end of every task, run `make fmt` and `make lint`.
- Do not ignore IDE, `gopls`, `go vet`, or test errors.
- Do not declare a task complete if any required verification step failed.
