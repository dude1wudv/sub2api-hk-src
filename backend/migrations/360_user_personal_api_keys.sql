-- 360_user_personal_api_keys.sql
-- 用户个人接口密钥（Personal API Key / uak_）：允许用户在个人账户页生成一把长期管理密钥，
-- 免浏览器 AT/RT 与网络指纹限制，默认严格只读；仅当用户经严格身份校验显式开启
-- allow_api_key_write = TRUE 后，才放行本人 /api/v1/keys* 写接口。
-- 数据库仅存不可逆 SHA-256 摘要（key_hash）与脱敏展示前缀（key_prefix）。

SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS user_personal_api_keys (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    key_prefix VARCHAR(32) NOT NULL,
    key_hash CHAR(64) NOT NULL UNIQUE,
    allow_api_key_write BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    last_used_ip VARCHAR(64) NOT NULL DEFAULT ''
);
