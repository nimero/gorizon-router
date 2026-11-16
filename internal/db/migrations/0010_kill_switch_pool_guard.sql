-- A kill-switch provider must never exist without a pool, even for the brief
-- window of a concurrent pool delete followed by ON DELETE SET NULL.
CREATE TRIGGER IF NOT EXISTS providers_kill_switch_pool_insert
BEFORE INSERT ON providers
WHEN NEW.kill_switch = 1 AND NEW.proxy_pool_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'kill-switch provider requires a proxy pool');
END;

CREATE TRIGGER IF NOT EXISTS providers_kill_switch_pool_update
BEFORE UPDATE OF kill_switch, proxy_pool_id ON providers
WHEN NEW.kill_switch = 1 AND NEW.proxy_pool_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'kill-switch provider requires a proxy pool');
END;
