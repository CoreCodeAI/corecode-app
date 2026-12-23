package controller

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

type studioSignInRequest struct {
	CodeChallenge string `json:"code_challenge"`
	Code          string `json:"code"`
	CodeVerifier  string `json:"code_verifier"`
}

// CreateStudioSignInCode gives the signed-in console a one-time code for the
// Creation Studio, with the only origin the console may hand it to.
func CreateStudioSignInCode(c *gin.Context) {
	identity, ok := middleware.GetSessionAuthIdentity(c)
	if !ok {
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("Unauthorized, insufficient privileges"))
		return
	}
	var request studioSignInRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	code, err := model.CreateStudioSignInCode(identity, request.CodeChallenge)
	if errors.Is(err, model.ErrStudioSignInInvalid) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err != nil {
		common.SysError(common.LogText("failed to create studio sign-in code: %v", err))
		common.ApiErrorT(c, "Database error, please contact the administrator")
		return
	}
	common.ApiSuccess(c, gin.H{"code": code, "origin": system_setting.CanvasStudioOrigin()})
}

// ExchangeStudioSignInCode turns a code and its PKCE verifier into the
// account's studio key. The studio calls it from its own origin without
// cookies; it words the failures itself, so they carry a stable code.
func ExchangeStudioSignInCode(c *gin.Context) {
	var request studioSignInRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		writeStudioSignInError(c, http.StatusBadRequest, "STUDIO_CODE_INVALID", model.ErrStudioSignInInvalid.Error())
		return
	}
	result, err := model.ExchangeStudioSignInCode(request.Code, request.CodeVerifier)
	switch {
	case errors.Is(err, model.ErrStudioSignInInvalid):
		writeStudioSignInError(c, http.StatusBadRequest, "STUDIO_CODE_INVALID", err.Error())
		return
	case errors.Is(err, model.ErrStudioTokenLimit):
		c.JSON(http.StatusConflict, gin.H{
			"success": false, "code": "STUDIO_KEY_LIMIT", "message": err.Error(),
			"data": gin.H{"max": operation_setting.GetMaxUserTokens()},
		})
		return
	case err != nil:
		common.SysError(common.LogText("studio sign-in failed: %v", err))
		writeStudioSignInError(c, http.StatusInternalServerError, "STUDIO_SIGN_IN_FAILED", "studio sign-in failed")
		return
	}

	action, content := "token.key_view", "API token key access"
	if result.Created {
		action, content = "token.create", "API token creation"
	}
	params := model.AuditFields{"id": result.Token.Id, "name": result.Token.Name}
	model.RecordAuditLog(c, model.AuditLog{
		UserId: result.User.Id, Username: result.User.Username, ActorRole: result.User.Role,
		Category: model.AuditCategorySecurity, Action: action, Content: content,
		Success: true, Status: http.StatusOK,
		Other: model.AuditOther{Op: &model.AuditOperation{Action: action, Params: params}},
	})
	common.ApiSuccess(c, gin.H{"key": "sk-" + result.Token.GetFullKey(), "username": result.User.Username})
}

func writeStudioSignInError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"success": false, "code": code, "message": message})
}
