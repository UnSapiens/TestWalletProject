-- ==========================================
-- 1. Таблицы и индексы
-- ==========================================

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS wallets (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_wallets_user_id ON wallets(user_id);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    idempotency_key VARCHAR(255) PRIMARY KEY,
    wallet_id UUID NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ==========================================
-- 2. USERS: Хранимые функции и процедуры
-- ==========================================

CREATE OR REPLACE PROCEDURE sp_user_create(
    p_id UUID,
    p_name VARCHAR,
    p_email VARCHAR,
    p_password_hash VARCHAR,
    p_created_at TIMESTAMPTZ,
    p_updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO users (id, name, email, password_hash, created_at, updated_at)
    VALUES (p_id, p_name, p_email, p_password_hash, p_created_at, p_updated_at);
END;
$$;

CREATE OR REPLACE FUNCTION fn_user_get_by_id(p_id UUID)
RETURNS TABLE (
    id UUID,
    name VARCHAR,
    email VARCHAR,
    password_hash VARCHAR,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT u.id, u.name, u.email, u.password_hash, u.created_at, u.updated_at
    FROM users u
    WHERE u.id = p_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_user_get_by_email(p_email VARCHAR)
RETURNS TABLE (
    id UUID,
    name VARCHAR,
    email VARCHAR,
    password_hash VARCHAR,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT u.id, u.name, u.email, u.password_hash, u.created_at, u.updated_at
    FROM users u
    WHERE u.email = p_email;
END;
$$;

CREATE OR REPLACE FUNCTION fn_user_get_all(p_limit INT, p_offset INT)
RETURNS TABLE (
    id UUID,
    name VARCHAR,
    email VARCHAR,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT u.id, u.name, u.email, u.created_at, u.updated_at
    FROM users u
    ORDER BY u.created_at DESC
    LIMIT p_limit OFFSET p_offset;
END;
$$;

CREATE OR REPLACE FUNCTION fn_user_update(
    p_id UUID,
    p_name VARCHAR,
    p_email VARCHAR,
    p_updated_at TIMESTAMPTZ
)
RETURNS INT
LANGUAGE plpgsql AS $$
DECLARE
    v_rows INT;
BEGIN
    UPDATE users
    SET name = p_name, email = p_email, updated_at = p_updated_at
    WHERE id = p_id;
    
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN v_rows;
END;
$$;

CREATE OR REPLACE FUNCTION fn_user_delete(p_id UUID)
RETURNS INT
LANGUAGE plpgsql AS $$
DECLARE
    v_rows INT;
BEGIN
    DELETE FROM users WHERE id = p_id;
    
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN v_rows;
END;
$$;

-- ==========================================
-- 3. WALLETS & IDEMPOTENCY: Хранимые функции
-- ==========================================

CREATE OR REPLACE PROCEDURE sp_wallet_create(
    p_id UUID,
    p_user_id UUID,
    p_balance BIGINT,
    p_created_at TIMESTAMPTZ,
    p_updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO wallets (id, user_id, balance, created_at, updated_at)
    VALUES (p_id, p_user_id, p_balance, p_created_at, p_updated_at);
END;
$$;

CREATE OR REPLACE FUNCTION fn_wallet_get_by_id(p_id UUID)
RETURNS TABLE (
    id UUID,
    user_id UUID,
    balance BIGINT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT w.id, w.user_id, w.balance, w.created_at, w.updated_at
    FROM wallets w
    WHERE w.id = p_id;
END;
$$;

CREATE OR REPLACE FUNCTION fn_wallet_get_for_update(p_id UUID)
RETURNS TABLE (
    id UUID,
    user_id UUID,
    balance BIGINT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT w.id, w.user_id, w.balance, w.created_at, w.updated_at
    FROM wallets w
    WHERE w.id = p_id
    FOR UPDATE;
END;
$$;

CREATE OR REPLACE FUNCTION fn_wallet_get_all(p_limit INT, p_offset INT)
RETURNS TABLE (
    id UUID,
    user_id UUID,
    balance BIGINT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY
    SELECT w.id, w.user_id, w.balance, w.created_at, w.updated_at
    FROM wallets w
    ORDER BY w.created_at DESC
    LIMIT p_limit OFFSET p_offset;
END;
$$;

CREATE OR REPLACE FUNCTION fn_wallet_update_balance(
    p_id UUID,
    p_balance BIGINT,
    p_updated_at TIMESTAMPTZ
)
RETURNS INT
LANGUAGE plpgsql AS $$
DECLARE
    v_rows INT;
BEGIN
    UPDATE wallets
    SET balance = p_balance, updated_at = p_updated_at
    WHERE id = p_id;
    
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN v_rows;
END;
$$;

CREATE OR REPLACE FUNCTION fn_wallet_delete(p_id UUID)
RETURNS INT
LANGUAGE plpgsql AS $$
DECLARE
    v_rows INT;
BEGIN
    DELETE FROM wallets WHERE id = p_id;
    
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN v_rows;
END;
$$;

CREATE OR REPLACE FUNCTION fn_idempotency_get(p_key VARCHAR)
RETURNS JSONB
LANGUAGE plpgsql AS $$
DECLARE
    v_resp JSONB;
BEGIN
    SELECT response_body INTO v_resp
    FROM idempotency_keys
    WHERE idempotency_key = p_key;
    
    RETURN v_resp;
END;
$$;

CREATE OR REPLACE PROCEDURE sp_idempotency_save(
    p_key VARCHAR,
    p_wallet_id UUID,
    p_response_body JSONB,
    p_created_at TIMESTAMPTZ
)
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO idempotency_keys (idempotency_key, wallet_id, response_body, created_at)
    VALUES (p_key, p_wallet_id, p_response_body, p_created_at)
    ON CONFLICT (idempotency_key) DO NOTHING;
END;
$$;
