package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// CoreCode addition: copies possible key accounts (model/crm_lead.go) to the
// sales team's Feishu Base. The server owns the columns it writes; the team's
// columns (account manager, contact status, notes) are never sent, so a sync
// cannot overwrite them. The tag column is set once, when the record is
// created, and is the team's from then on. The system task runner gives one
// pass at a time across both release colors.

const (
	crmLeadSyncBatch = 50
	// feishuRecordIdNotFound is Bitable's answer to an update of a record
	// someone deleted; the lead is then written as a new record.
	feishuRecordIdNotFound = 1254043
	crmLeadTag             = "潜在大客户"
)

// The Feishu endpoint and client; tests replace them.
var (
	crmFeishuBaseURL    = "https://open.feishu.cn"
	crmFeishuHTTPClient = func() *http.Client {
		client := *GetSSRFProtectedHTTPClient()
		client.Timeout = 15 * time.Second
		return &client
	}
)

// crmSourceNames are the options of the Base's 触发原因 column. Rename the
// top-up one there and here together if topup_min_money changes.
var crmSourceNames = map[string]string{
	model.CrmLeadSourceTopUp:   "单笔充值≥¥300",
	model.CrmLeadSourceInvoice: "首次申请开票",
}

// CrmLeadSyncResult is a pass's task result.
type CrmLeadSyncResult struct {
	Synced int      `json:"synced"`
	Failed int      `json:"failed"`
	Errors []string `json:"errors,omitempty"`
}

type feishuTenantToken struct {
	mu        sync.Mutex
	key       string
	token     string
	expiresAt time.Time
}

var crmFeishuToken feishuTenantToken

// get returns a tenant access token for the app, reusing one until five
// minutes before it expires.
func (t *feishuTenantToken) get(ctx context.Context, appId string, appSecret string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := appId + "\x00" + appSecret
	if t.key == key && t.token != "" && time.Now().Before(t.expiresAt) {
		return t.token, nil
	}
	var answer struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	body := map[string]string{"app_id": appId, "app_secret": appSecret}
	if err := crmFeishuCall(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal", "", body, &answer); err != nil {
		return "", err
	}
	if answer.Code != 0 || answer.TenantAccessToken == "" {
		return "", fmt.Errorf("feishu token: code %d: %s", answer.Code, answer.Msg)
	}
	t.key, t.token = key, answer.TenantAccessToken
	t.expiresAt = time.Now().Add(time.Duration(max(answer.Expire-300, 60)) * time.Second)
	return t.token, nil
}

// reset drops the token, so the next pass asks for a new one: a revoked or
// rotated token answers every write with an error.
func (t *feishuTenantToken) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.token = ""
}

// crmFeishuCall sends one request and decodes the JSON answer into out.
// Feishu reports most failures with a nonzero code, which the caller reads.
func crmFeishuCall(ctx context.Context, method string, path string, token string, body any, out any) error {
	payload, err := common.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, crmFeishuBaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := crmFeishuHTTPClient().Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := common.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("feishu answered status %d with an unreadable body", response.StatusCode)
	}
	return nil
}

type feishuRecordAnswer struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Record struct {
			RecordId string `json:"record_id"`
		} `json:"record"`
	} `json:"data"`
}

// crmLeadFields is the lead's row as the server owns it.
func crmLeadFields(lead *model.CrmLead, user model.CrmLeadUser, paid float64) map[string]any {
	status := "待弹出"
	switch {
	case lead.WechatId != "":
		status = "已填微信"
	case lead.PromptedTime > 0:
		status = "已弹出"
	}
	source := crmSourceNames[lead.Source]
	if source == "" {
		source = lead.Source
	}
	fields := map[string]any{
		"用户ID":  strconv.Itoa(lead.UserId),
		"用户名":   user.Username,
		"触发原因":  source,
		"触发金额":  lead.SourceMoney,
		"触发时间":  lead.SourceTime * 1000,
		"累计充值":  paid,
		"弹窗状态":  status,
		"客户微信号": lead.WechatId,
	}
	if user.Email != "" {
		fields["邮箱"] = user.Email
	}
	if user.Username != "" {
		address := strings.TrimRight(system_setting.ServerAddress, "/")
		fields["控制台链接"] = map[string]string{
			"link": address + "/users?filter=" + url.QueryEscape(user.Username),
			"text": user.Username,
		}
	}
	return fields
}

// writeCrmLead creates or updates the lead's record and returns its id.
func writeCrmLead(ctx context.Context, setting *operation_setting.CrmLeadSetting, token string, lead *model.CrmLead, fields map[string]any) (string, error) {
	records := "/open-apis/bitable/v1/apps/" + url.PathEscape(setting.FeishuBaseToken) + "/tables/" + url.PathEscape(setting.FeishuTableId) + "/records"
	if lead.FeishuRecordId != "" {
		var answer feishuRecordAnswer
		if err := crmFeishuCall(ctx, http.MethodPut, records+"/"+url.PathEscape(lead.FeishuRecordId), token, map[string]any{"fields": fields}, &answer); err != nil {
			return "", err
		}
		if answer.Code == 0 {
			return lead.FeishuRecordId, nil
		}
		if answer.Code != feishuRecordIdNotFound {
			return "", fmt.Errorf("feishu update: code %d: %s", answer.Code, answer.Msg)
		}
	}
	fields["标签"] = []string{crmLeadTag}
	var answer feishuRecordAnswer
	if err := crmFeishuCall(ctx, http.MethodPost, records, token, map[string]any{"fields": fields}, &answer); err != nil {
		return "", err
	}
	if answer.Code != 0 || answer.Data.Record.RecordId == "" {
		return "", fmt.Errorf("feishu create: code %d: %s", answer.Code, answer.Msg)
	}
	return answer.Data.Record.RecordId, nil
}

// RunCrmLeadSync copies up to one batch of changed leads to the Feishu Base.
// A lead that fails keeps its error on the row and is tried again next pass.
func RunCrmLeadSync(ctx context.Context) (*CrmLeadSyncResult, error) {
	setting := operation_setting.GetCrmLeadSetting()
	result := &CrmLeadSyncResult{}
	if !setting.SyncReady() {
		return result, nil
	}
	leads, err := model.ListCrmLeadsToSync(crmLeadSyncBatch)
	if err != nil || len(leads) == 0 {
		return result, err
	}
	userIds := make([]int, 0, len(leads))
	for _, lead := range leads {
		userIds = append(userIds, lead.UserId)
	}
	users, err := model.CrmLeadUsers(userIds)
	if err != nil {
		return result, err
	}
	paid, err := model.UsersPaidMoney(userIds)
	if err != nil {
		return result, err
	}
	token, err := crmFeishuToken.get(ctx, strings.TrimSpace(setting.FeishuAppId), strings.TrimSpace(setting.FeishuAppSecret))
	if err != nil {
		return result, err
	}
	for _, lead := range leads {
		fields := crmLeadFields(lead, users[lead.UserId], paid[lead.UserId])
		recordId, err := writeCrmLead(ctx, setting, token, lead, fields)
		if err == nil {
			err = model.MarkCrmLeadSynced(lead.Id, lead.Revision, recordId)
		}
		if err != nil {
			crmFeishuToken.reset()
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("user %d: %s", lead.UserId, err.Error()))
			if noteErr := model.NoteCrmLeadSyncError(lead.Id, err.Error()); noteErr != nil {
				common.SysError(common.LogText("crm lead sync error not recorded id=%d error=%q", lead.Id, noteErr.Error()))
			}
			continue
		}
		result.Synced++
	}
	if result.Synced == 0 && result.Failed > 0 {
		return result, fmt.Errorf("no lead synced: %s", result.Errors[0])
	}
	return result, nil
}
