# antislop follow-up to audit 002

All seven findings were approved and fixed, plus the owner's request to move the combo limits into a collapsible block.

| # | Result |
|---|--------|
| 1 | The combo editor has one `[+] Timeouts and retries` block. It lists all steps in one grid with a single header row, and opens by itself only when a value is set. |
| 2 | The settings row title is gone. The Save button sits at the end of the Failover group. |
| 3 | The combo-level values are the "All steps" row of the same grid, so the step values clearly sit under it. |
| 4 | The step summary prints only the values that are set. The combo card shows the combo-level timeout and retries as chips. |
| 5 | The Russian UI says "Фоллбэк". The guide and the history say "provider paused", and the reset button reads "Clear pause". |
| 6 | The pause countdown is whole seconds. |
| 7 | Comments are cut to the ones that carry a reason: the security note on `describeAttemptError`, `ModalitiesExplicit`, `Priority`, `retryableFailure`. |

Checked in a browser at 1440 and 390 px: the combo drawer, the Failover settings group. Go tests, `go vet` and the 270 visual checks pass.
