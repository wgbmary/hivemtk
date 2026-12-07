-- 106_wechat_shop_accounts.sql
-- 微信小店自研客服独立账号表。凭证不得与企微客服或微信公众号账号共用。
CREATE TABLE IF NOT EXISTS wechat_shop_accounts (
    id                BIGSERIAL PRIMARY KEY,
    tenant_id         BIGINT       NOT NULL DEFAULT 1,
    owner_user_id     BIGINT       NOT NULL DEFAULT 0,
    account_name      VARCHAR(100) NOT NULL,
    app_id            VARCHAR(64)  NOT NULL,
    app_secret        VARCHAR(200) NOT NULL,
    token             VARCHAR(200) NOT NULL,
    aes_key           VARCHAR(200) NOT NULL,
    ai_agent_enabled  BOOLEAN      NOT NULL DEFAULT false,
    status            INT          NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_wechat_shop_accounts_tenant_id ON wechat_shop_accounts (tenant_id);
CREATE INDEX IF NOT EXISTS idx_wechat_shop_accounts_app_id ON wechat_shop_accounts (app_id);

-- 离线部署若已启用 channel_type_enum，需允许小店渠道写入消息中台。
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'channel_type_enum')
       AND NOT EXISTS (
           SELECT 1 FROM pg_enum e
           JOIN pg_type t ON t.oid = e.enumtypid
           WHERE t.typname = 'channel_type_enum' AND e.enumlabel = 'wechatshop'
       ) THEN
        ALTER TYPE channel_type_enum ADD VALUE 'wechatshop';
    END IF;
END $$;
