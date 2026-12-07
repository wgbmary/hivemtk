package repository

import (
	"context"

	"gorm.io/gorm"

	"hivemtk-user/internal/model"
	_db "hivemtk-user/internal/pkg/db"
)

// WeChatShopAccountRepository 只负责微信小店自研客服账号持久化。
type WeChatShopAccountRepository struct{ db *gorm.DB }

func NewWeChatShopAccountRepository() *WeChatShopAccountRepository {
	return &WeChatShopAccountRepository{db: _db.GetDB()}
}

func (r *WeChatShopAccountRepository) SetDB(_ context.Context, db *gorm.DB) {
	if db != nil {
		r.db = db
	}
}

func (r *WeChatShopAccountRepository) Create(ctx context.Context, account *model.WeChatShopAccount) error {
	if r.db == nil {
		return gorm.ErrInvalidDB
	}
	return r.db.WithContext(ctx).Create(account).Error
}

func (r *WeChatShopAccountRepository) GetByID(ctx context.Context, id uint) (*model.WeChatShopAccount, error) {
	if r.db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if id == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var account model.WeChatShopAccount
	if err := r.db.WithContext(ctx).First(&account, id).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (r *WeChatShopAccountRepository) Update(ctx context.Context, account *model.WeChatShopAccount) error {
	if r.db == nil {
		return gorm.ErrInvalidDB
	}
	return saveWholeRow(r.db.WithContext(ctx), account)
}
