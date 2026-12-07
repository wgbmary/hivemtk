package model

import "time"

// WeChatShopAccount 微信小店自研客服账号。
//
// 与企业微信客服分表保存：两者的 AppID/Secret 语义、回调验签和发送接口均不同，
// 独立账号表让回调账号 ID 只有一个租户归属真值来源。
type WeChatShopAccount struct {
	TenantID uint `gorm:"not null;default:1;index" json:"tenant_id"`

	ID uint `gorm:"primaryKey;autoIncrement" json:"id"`

	OwnerUserID    uint      `gorm:"default:0" json:"owner_user_id"`
	AccountName    string    `gorm:"type:varchar(100);not null" json:"account_name"`
	AppID          string    `gorm:"type:varchar(64);not null;index" json:"app_id"`
	AppSecret      string    `gorm:"type:varchar(200);not null" json:"-"`
	Token          string    `gorm:"type:varchar(200);not null" json:"-"`
	AESKey         string    `gorm:"type:varchar(200);not null" json:"-"`
	AIAgentEnabled bool      `gorm:"default:false" json:"ai_agent_enabled"`
	Status         int       `gorm:"default:1" json:"status"`
	CreatedAt      time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (WeChatShopAccount) TableName() string { return "wechat_shop_accounts" }
