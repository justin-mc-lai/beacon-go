# Independent QA report

- verdict: PASS
- candidate: c375eaec456d88a385ed0ee1ef4fb5555a5632e4
- binary: a28caa15809a35904273d49f8676684d2faf5d4e0035e09c51f3ce0dd54b0fe3
- checker: independent-install-review ses_ddb662c20ffeQ5CoiXsSH5Qj9M
- tests: go build ./...; go test ./... -count=1; go vet ./...; bash scripts/check_version_consistency.sh; bash scripts/check_kernel_deps.sh; bash e2e/run_e2e.sh; targeted TestVerifyAuditSkipsDeprecatedEmptyModules Red FAIL then Green PASS (all final runs exit 0)

## Scope
Candidate local install only. Not a release verdict, not full tree verified, and not all S1-S6 tasks closed.

## Known risks
- driver load/Tick remains outside program.lock for the shared turn window; closeout is locked.
- cross-process bind/checkpoint recovery is not proven; only goroutine barrier evidence exists.
- workflowRunFeature error codes are mapped to workflow_feature_ambiguous in Missing while detailed codes remain in Next.
- acceptance nodes are owner-exempt by design; HTML review remains the semantic guard.
