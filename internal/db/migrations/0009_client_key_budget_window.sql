-- The live budget ledger needs the current reset window to survive restarts.
ALTER TABLE client_keys ADD COLUMN budget_window_start INTEGER NOT NULL DEFAULT 0;
