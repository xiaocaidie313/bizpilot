package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func (r *Repository) CreateConversation(v *types.Conversation) error {
	return normalize(r.db.Omit("Shop").Create(v).Error)
}
func (r *Repository) GetConversation(shop, id uint, lock bool) (types.Conversation, error) {
	q := r.ownedConversations()
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v types.Conversation
	err := q.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) ListConversations(shop uint, opt types.ListOptions) ([]types.Conversation, types.Pagination, error) {
	return list[types.Conversation](r.db.Model(&types.Conversation{}).Where("shop_id = ?", shop), opt, map[string]string{"updated_at": "updated_at", "id": "id"})
}
func (r *Repository) UpdateConversation(v *types.Conversation, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}
func (r *Repository) CreateAgentRun(v *types.AgentRun) error {
	return normalize(r.db.Omit("Conversation").Create(v).Error)
}
func (r *Repository) GetAgentRun(shop, id uint) (types.AgentRun, error) {
	var v types.AgentRun
	err := r.db.Where("shop_id = ? AND id = ?", shop, id).Where("conversation_id IN (?)", r.ownedConversations().Select("id")).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) FindAgentRequest(conversation uint, key string) (*types.AgentRun, error) {
	v := []types.AgentRun{}
	err := r.db.Where("conversation_id = ? AND client_request_id = ?", conversation, key).Limit(1).Find(&v).Error
	if err != nil {
		return nil, normalize(err)
	}
	if len(v) == 0 {
		return nil, nil
	}
	return &v[0], nil
}
func (r *Repository) UpdateAgentRun(v *types.AgentRun, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}
func (r *Repository) AppendConversationMessage(c *types.Conversation, v *types.ConversationMessage) error {
	c.NextSeq++
	v.ConversationID = c.ID
	v.Seq = c.NextSeq
	if err := r.db.Omit("Conversation").Create(v).Error; err != nil {
		return normalize(err)
	}
	return r.UpdateConversation(c, map[string]any{"next_seq": c.NextSeq, "updated_at": time.Now()})
}
func (r *Repository) GetConversationMessage(conversation, id uint) (types.ConversationMessage, error) {
	var v types.ConversationMessage
	err := r.db.Where("conversation_id = ? AND id = ?", conversation, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) ConversationMessages(conversation uint, before int64, limit int) ([]types.ConversationMessage, error) {
	v := []types.ConversationMessage{}
	q := r.db.Where("conversation_id = ?", conversation)
	if before > 0 {
		q = q.Where("seq < ?", before)
	}
	err := q.Order("seq desc").Limit(limit).Find(&v).Error
	for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
		v[i], v[j] = v[j], v[i]
	}
	return v, normalize(err)
}
func (r *Repository) CompletedConversationMessages(conversation uint, after int64) ([]types.ConversationMessage, error) {
	v := []types.ConversationMessage{}
	err := r.db.Where("conversation_id = ? AND seq > ? AND (run_id IN (SELECT id FROM agent_runs WHERE conversation_id = ? AND status = ?) OR id IN (SELECT user_message_id FROM agent_runs WHERE conversation_id = ? AND status = ?))", conversation, after, conversation, "completed", conversation, "completed").Order("seq asc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) ConversationRuns(conversation uint, ids []uint) ([]types.AgentRun, error) {
	v := []types.AgentRun{}
	if len(ids) == 0 {
		return v, nil
	}
	err := r.db.Where("conversation_id = ? AND id IN ?", conversation, ids).Order("id asc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) CreateAgentToolCall(v *types.AgentToolCall) error {
	return normalize(r.db.Omit("Run").Create(v).Error)
}
func (r *Repository) GetAgentToolCall(run uint, call string) (types.AgentToolCall, error) {
	var v types.AgentToolCall
	err := r.db.Where("run_id = ? AND provider_call_id = ?", run, call).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) UpdateAgentToolCall(v *types.AgentToolCall, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}
func (r *Repository) AgentToolCalls(run uint) ([]types.AgentToolCall, error) {
	v := []types.AgentToolCall{}
	err := r.db.Where("run_id = ?", run).Order("id asc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) FinishRunningTools(run uint, status string, now time.Time) error {
	return normalize(r.db.Model(&types.AgentToolCall{}).Where("run_id = ? AND status IN ?", run, []string{"running", "queued"}).Updates(map[string]any{"status": status, "finished_at": now, "error_code": "RUN_INTERRUPTED", "error_message": "所属执行已终止"}).Error)
}
func (r *Repository) ExpiredAgentRuns(now time.Time) ([]types.AgentRun, error) {
	v := []types.AgentRun{}
	err := r.db.Where("status = ? AND lease_until <= ?", "running", now).Where("shop_id IN (?)", r.shopQuery().Select("id")).Limit(100).Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) LatestConversationSummary(conversation uint) (*types.ConversationSummary, error) {
	v := []types.ConversationSummary{}
	err := r.db.Where("conversation_id = ?", conversation).Order("version desc").Limit(1).Find(&v).Error
	if err != nil {
		return nil, normalize(err)
	}
	if len(v) == 0 {
		return nil, nil
	}
	return &v[0], nil
}
func (r *Repository) CreateConversationSummary(v *types.ConversationSummary) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) DeleteConversationData(conversation uint) error {
	for _, model := range []any{&types.AgentToolCall{}, &types.ConversationMessage{}, &types.ConversationSummary{}, &types.AgentRun{}} {
		if err := r.db.Where("conversation_id = ?", conversation).Delete(model).Error; err != nil {
			return normalize(err)
		}
	}
	return normalize(r.db.Delete(&types.Conversation{}, conversation).Error)
}

func (r *Repository) LatestConversationUser(conversation uint) (types.ConversationMessage, error) {
	var v types.ConversationMessage
	err := r.db.Where("conversation_id = ? AND role = ?", conversation, "user").Order("seq desc").First(&v).Error
	return v, normalize(err)
}

func (r *Repository) SearchConversationMessages(conversation uint, keyword string, limit int) ([]types.ConversationMessage, error) {
	rows := []types.ConversationMessage{}
	q := r.db.Where("conversation_id = ?", conversation)
	if keyword != "" {
		q = q.Where("LOWER(content_json) LIKE ?", "%"+strings.ToLower(keyword)+"%")
	}
	err := q.Order("seq desc").Limit(limit).Find(&rows).Error
	return rows, normalize(err)
}
