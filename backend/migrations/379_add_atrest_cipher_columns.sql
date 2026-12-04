-- at-rest 加密（阶段一，加列，不动数据）：
--   * accounts.credentials_cipher: 整段 credentials 的 enc:v2: 密文；
--   * proxies.password_cipher:   代理密码的 enc:v2: 密文；
--   * api_keys.key_cipher:       HK 双轨兼容层——仅内部托管型 Key（如 chat-demo / 公益池托管凭证）
--                                保存 enc:v2: 密文，普通用户 Key 保持 NULL（仅存哈希 + 浏览器端封存密文）。
--
-- 幂等：IF NOT EXISTS，可重复执行；旧二进制不读新列，新二进制密文为空时回退读明文，回滚安全。
ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS credentials_cipher TEXT;

ALTER TABLE proxies
    ADD COLUMN IF NOT EXISTS password_cipher TEXT;

ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS key_cipher TEXT;

COMMENT ON COLUMN accounts.credentials_cipher IS
    'enc:v2: at-rest ciphertext of the full credentials JSON object; empty for legacy plaintext rows';

COMMENT ON COLUMN proxies.password_cipher IS
    'enc:v2: at-rest ciphertext of the proxy password; empty for legacy plaintext rows';

COMMENT ON COLUMN api_keys.key_cipher IS
    'HK dual-track compatibility: enc:v2: at-rest ciphertext for internally managed keys (chat/charity) only; NULL for regular user keys';
