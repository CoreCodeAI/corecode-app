package controller

import (
	"errors"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// CoreCode addition: the account-manager prompt (model/crm_lead.go).

// crmWechatIdPattern accepts what people give as a WeChat contact: a WeChat
// ID (letters, digits, _ and -), a phone number (+ and digits) or a QQ email.
// It keeps formulas and markup out of the Feishu Base.
var crmWechatIdPattern = regexp.MustCompile(`^[A-Za-z0-9_\-+.@]{2,64}$`)

// GetCrmPrompt tells the console whether to show the prompt.
func GetCrmPrompt(c *gin.Context) {
	state, err := model.GetCrmPromptState(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, state)
}

// MarkCrmPromptShown records that the console showed the prompt, so it is
// never shown again.
func MarkCrmPromptShown(c *gin.Context) {
	err := model.MarkCrmPromptShown(c.GetInt("id"))
	if errors.Is(err, model.ErrCrmLeadNotFound) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

type crmWechatRequest struct {
	WechatId string `json:"wechat_id"`
}

// SubmitCrmWechat stores the WeChat ID a customer left in the prompt.
func SubmitCrmWechat(c *gin.Context) {
	var request crmWechatRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	wechatId := strings.TrimSpace(request.WechatId)
	if !crmWechatIdPattern.MatchString(wechatId) {
		common.ApiErrorT(c, "Enter a valid WeChat ID")
		return
	}
	err := model.SaveCrmLeadWechat(c.GetInt("id"), wechatId)
	if errors.Is(err, model.ErrCrmLeadNotFound) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
