package controller

import (
	"net/http"

	"hivemtk-user/internal/middleware"
	"hivemtk-user/internal/service"

	"github.com/gin-gonic/gin"
)

// WeChatShopVerify 小店回调 GET 地址验证，验签通过才原样回显 echostr。
func (c *WebhookController) WeChatShopVerify(ctx *gin.Context) {
	if c.svc == nil {
		ctx.String(http.StatusServiceUnavailable, "webhook service unavailable")
		return
	}
	reqCtx := middleware.InjectLangToCtx(ctx.Request.Context(), c.langResolver, "", 0)
	reqCtx, accountID, bound := c.bindCallbackTenant(ctx, reqCtx, service.ChannelWeChatShop, ctx.Param("account_id"))
	if !bound {
		return
	}
	query := map[string]string{
		"signature": ctx.Query("signature"), "timestamp": ctx.Query("timestamp"),
		"nonce": ctx.Query("nonce"), "echostr": ctx.Query("echostr"),
	}
	if query["signature"] == "" || query["timestamp"] == "" || query["nonce"] == "" || query["echostr"] == "" {
		ctx.String(http.StatusBadRequest, "missing signature params")
		return
	}
	echo, err := c.svc.HandleWeChatShopVerify(reqCtx, accountID, query)
	if err != nil {
		ctx.String(http.StatusUnauthorized, err.Error())
		return
	}
	ctx.String(http.StatusOK, echo)
}

// WeChatShopReceive 接收安全模式密文；平台成功回包必须是 success 或空串。
func (c *WebhookController) WeChatShopReceive(ctx *gin.Context) {
	if c.svc == nil {
		ctx.String(http.StatusServiceUnavailable, "webhook service unavailable")
		return
	}
	accountID := ctx.Param("account_id")
	reqCtx := middleware.InjectLangToCtx(ctx.Request.Context(), c.langResolver, "", 0)
	reqCtx, canonicalAccountID, bound := c.bindCallbackTenant(ctx, reqCtx, service.ChannelWeChatShop, accountID)
	if !bound {
		return
	}
	body, err := service.ReadAll(ctx.Request.Body)
	if err != nil {
		ctx.String(http.StatusBadRequest, "read body failed")
		return
	}
	result, err := c.svc.Receive(reqCtx, &service.ReceiveRequest{
		Channel: service.ChannelWeChatShop, AccountID: canonicalAccountID, Body: body,
		Headers: extractHeaders(ctx), SourceIP: ctx.ClientIP(), Query: extractQuery(ctx),
	})
	if err != nil {
		ctx.String(http.StatusInternalServerError, "receive failed")
		return
	}
	if result.QueueFull {
		ctx.Header("Retry-After", "30")
		ctx.String(http.StatusServiceUnavailable, "queue full")
		return
	}
	if !result.Accepted {
		status := http.StatusBadRequest
		if result.VerifyFail {
			status = http.StatusUnauthorized
		}
		if result.RateLimit {
			status = http.StatusTooManyRequests
		}
		ctx.String(status, "callback rejected")
		return
	}
	ctx.String(http.StatusOK, "success")
}
