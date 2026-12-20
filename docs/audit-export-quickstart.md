# Audit export quickstart

Request `GET /api/audit/export.zip` and extract the ZIP into `audit-export/` directly under the repository root. The archive contains:

- `audit-export.json` — the full audit ledger.
- `README.txt` — verification instructions.
- `verify.ps1` and `verify.sh` — PowerShell and shell wrappers that check file hashes before running the verifier.
- `SHA256SUMS` — SHA-256 hashes for the four files above.

## Verify offline

Open a terminal in the extracted folder. With Go and the project dependencies available locally, build the verifier once:

```sh
go build -o ../arnoex-verify ../cmd/arnoex-verify
```

**Without a key**, check the manifest, event chain, checkpoint anchors and counts. The result includes `signature_check_skipped: true`.

```sh
../arnoex-verify -input audit-export.json
```

**With a key**, also verify every checkpoint HMAC. Use the matching key supplied separately from the ZIP:

```sh
../arnoex-verify -input audit-export.json -key-file ../../audit.key
```

Direct JSON verification does not check `SHA256SUMS`. To check the archive as well, save the original ZIP as `../audit-export.zip` and use `-input ../audit-export.zip` instead.

## Verifier exit codes

- `0` — All requested checks passed.
- `1` — The document failed verification.
- `2` — Usage, I/O or schema error.
