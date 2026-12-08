package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFeishuBotWebhookAndSignature(t *testing.T) {
	for webhookURL, valid := range map[string]bool{
		"": true,
		"https://open.feishu.cn/open-apis/bot/v2/hook/0f1e2d3c-aaaa-bbbb":    true,
		" https://open.larksuite.com/open-apis/bot/v2/hook/0f1e2d3c ":        true,
		"https://open.feishu.cn/open-apis/bot/v2/hook/":                      false,
		"http://open.feishu.cn/open-apis/bot/v2/hook/0f1e2d3c":               false,
		"https://open.feishu.cn.evil.example/open-apis/bot/v2/hook/0f1e2d3c": false,
		"https://open.feishu.cn/open-apis/bot/v2/hook/x/../../../other":      false,
		"https://example.com/webhook":                                        false,
	} {
		assert.Equal(t, valid, ValidateFeishuBotWebhook(webhookURL) == nil, webhookURL)
	}

	// base64(HMAC-SHA256(key="1599360473\nsecret", message="")), as Feishu's
	// own Python sample computes it.
	assert.Equal(t, "q4jswNiMy51J5JuQV566yJat0/lQ/c+22kINzUgKsGU=", feishuBotSign(1599360473, "secret"))

	assert.NoError(t, feishuBotResult(200, []byte(`{"code":0,"msg":"success","data":{}}`)))
	assert.ErrorContains(t, feishuBotResult(200, []byte(`{"code":19021,"msg":"sign match fail or timestamp is not within one hour from current time"}`)), "19021")
	assert.Error(t, feishuBotResult(400, []byte(`not json`)))
	assert.Error(t, feishuBotResult(200, []byte(`not json`)))
}

// feishuBaseStub answers the token and Bitable record calls the CRM sync
// makes, and keeps every record write it received.
type feishuBaseStub struct {
	mu         sync.Mutex
	writes     []feishuBaseWrite
	tokens     int
	nextRecord int
	gone       map[string]bool
	failCreate bool
}

type feishuBaseWrite struct {
	Method string
	Record string
	Fields map[string]any
}

func (s *feishuBaseStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
		s.tokens++
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","tenant_access_token":"t-1","expire":7200}`))
		return
	}
	const records = "/open-apis/bitable/v1/apps/base1/tables/tbl1/records"
	if r.Header.Get("Authorization") != "Bearer t-1" || !strings.HasPrefix(r.URL.Path, records) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var body struct {
		Fields map[string]any `json:"fields"`
	}
	_ = common.DecodeJson(r.Body, &body)
	record := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, records), "/")
	s.writes = append(s.writes, feishuBaseWrite{Method: r.Method, Record: record, Fields: body.Fields})
	switch {
	case r.Method == http.MethodPut && s.gone[record]:
		_, _ = w.Write([]byte(`{"code":1254043,"msg":"RecordIdNotFound"}`))
	case r.Method == http.MethodPut:
		_, _ = fmt.Fprintf(w, `{"code":0,"data":{"record":{"record_id":%q}}}`, record)
	case s.failCreate:
		_, _ = w.Write([]byte(`{"code":1254068,"msg":"URLFieldConvFail"}`))
	default:
		s.nextRecord++
		_, _ = fmt.Fprintf(w, `{"code":0,"data":{"record":{"record_id":"rec%d"}}}`, s.nextRecord)
	}
}

func (s *feishuBaseStub) takeWrites() []feishuBaseWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	writes := s.writes
	s.writes = nil
	return writes
}

func setupCrmLeadSyncTest(t *testing.T) *feishuBaseStub {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.TopUp{}, &model.CrmLead{}))
	stub := &feishuBaseStub{gone: map[string]bool{}}
	server := httptest.NewServer(stub)
	previousDB, previousSetting, previousAddress := model.DB, *operation_setting.GetCrmLeadSetting(), system_setting.ServerAddress
	previousURL, previousClient := crmFeishuBaseURL, crmFeishuHTTPClient
	model.DB = db
	*operation_setting.GetCrmLeadSetting() = operation_setting.CrmLeadSetting{Enabled: true, TopUpMinMoney: 300,
		FeishuAppId: "cli_1", FeishuAppSecret: "s", FeishuBaseToken: "base1", FeishuTableId: "tbl1"}
	system_setting.ServerAddress = "https://corecode.example/"
	crmFeishuBaseURL, crmFeishuHTTPClient = server.URL, server.Client
	crmFeishuToken.reset()
	t.Cleanup(func() {
		server.Close()
		model.DB = previousDB
		*operation_setting.GetCrmLeadSetting() = previousSetting
		system_setting.ServerAddress = previousAddress
		crmFeishuBaseURL, crmFeishuHTTPClient = previousURL, previousClient
		crmFeishuToken.reset()
	})
	return stub
}

// The sync writes only the server's columns: the tag once, on creation, and
// never the sales team's account manager, contact status or notes. A lead
// is written again only after it changes, a record someone deleted is
// created anew, and a failed write stays queued with its error.
func TestCrmLeadSyncWritesOnlyServerColumns(t *testing.T) {
	stub := setupCrmLeadSyncTest(t)
	user := &model.User{Username: "alice", Email: "alice@example.com", Password: "x", AffCode: "a1"}
	require.NoError(t, model.DB.Create(user).Error)
	require.NoError(t, model.DB.Create(&model.TopUp{UserId: user.Id, Money: 300, Status: common.TopUpStatusSuccess, PaymentProvider: model.PaymentProviderStripe, TradeNo: "t1"}).Error)
	require.NoError(t, model.DB.Create(&model.TopUp{UserId: user.Id, Money: 120.5, Status: common.TopUpStatusSuccess, PaymentProvider: model.PaymentProviderChainDeposit, TradeNo: "t2"}).Error)
	model.RecordCrmLead(user.Id, model.CrmLeadSourceTopUp, "t1", 300)

	result, err := RunCrmLeadSync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, result.Synced)
	writes := stub.takeWrites()
	require.Len(t, writes, 1)
	assert.Equal(t, http.MethodPost, writes[0].Method)
	assert.Equal(t, map[string]any{
		"用户ID": strconv.Itoa(user.Id), "用户名": "alice", "邮箱": "alice@example.com",
		"控制台链接": map[string]any{"link": "https://corecode.example/users?filter=alice", "text": "alice"},
		"触发原因":  "单笔充值≥¥300", "触发金额": 300.0, "触发时间": writes[0].Fields["触发时间"], "累计充值": 420.5,
		"弹窗状态": "待弹出", "客户微信号": "", "标签": []any{"潜在大客户"},
	}, writes[0].Fields)
	assert.NotZero(t, writes[0].Fields["触发时间"])

	_, err = RunCrmLeadSync(context.Background())
	require.NoError(t, err)
	assert.Empty(t, stub.takeWrites(), "an unchanged lead is not written again")

	require.NoError(t, model.SaveCrmLeadWechat(user.Id, "wxid_alice"))
	_, err = RunCrmLeadSync(context.Background())
	require.NoError(t, err)
	writes = stub.takeWrites()
	require.Len(t, writes, 1)
	assert.Equal(t, http.MethodPut, writes[0].Method)
	assert.Equal(t, "rec1", writes[0].Record)
	assert.Equal(t, "wxid_alice", writes[0].Fields["客户微信号"])
	assert.Equal(t, "已填微信", writes[0].Fields["弹窗状态"])
	for _, teamColumn := range []string{"标签", "触达状态", "客户经理", "销售经理", "跟进记录", "下次跟进"} {
		assert.NotContains(t, writes[0].Fields, teamColumn)
	}

	stub.gone["rec1"] = true
	require.NoError(t, model.DB.Model(&model.CrmLead{}).Where("user_id = ?", user.Id).Update("revision", gorm.Expr("revision + 1")).Error)
	_, err = RunCrmLeadSync(context.Background())
	require.NoError(t, err)
	writes = stub.takeWrites()
	require.Len(t, writes, 2)
	assert.Equal(t, http.MethodPost, writes[1].Method, "a deleted record is created again")
	var lead model.CrmLead
	require.NoError(t, model.DB.Where("user_id = ?", user.Id).Take(&lead).Error)
	assert.Equal(t, "rec2", lead.FeishuRecordId)
	assert.Equal(t, lead.Revision, lead.SyncedRevision)

	bob := &model.User{Username: "bob", Password: "x", AffCode: "b1"}
	require.NoError(t, model.DB.Create(bob).Error)
	model.RecordCrmLead(bob.Id, model.CrmLeadSourceInvoice, "9", 50)
	stub.failCreate = true
	result, err = RunCrmLeadSync(context.Background())
	assert.Error(t, err)
	assert.Equal(t, 1, result.Failed)
	var bobLead model.CrmLead
	require.NoError(t, model.DB.Where("user_id = ?", bob.Id).Take(&bobLead).Error)
	assert.Contains(t, bobLead.SyncError, "1254068")
	assert.Zero(t, bobLead.SyncedRevision, "a failed lead is tried again")
	stub.failCreate = false
	result, err = RunCrmLeadSync(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, result.Synced)
	writes = stub.takeWrites()
	assert.NotContains(t, writes[len(writes)-1].Fields, "邮箱", "an account without email sends no email")
	assert.Equal(t, "首次申请开票", writes[len(writes)-1].Fields["触发原因"])
	assert.Equal(t, 2, stub.tokens, "the token is reused until a write fails")
}
