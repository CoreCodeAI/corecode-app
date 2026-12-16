package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

func (task *Task) upstreamIdentity() *string {
	id := task.PrivateData.UpstreamTaskID
	if id == "" || task.Status == TaskStatusSuccess || task.Status == TaskStatusFailure {
		return nil
	}
	// Prefix the account length to keep arbitrary IDs unambiguous and hash
	// the exact bytes so database collations cannot fold distinct IDs.
	account := task.PrivateData.CredentialAccount
	key := fmt.Sprintf("%d:%d:%s%s", task.ChannelId, len(account), account, id)
	digest := fmt.Sprintf("%x", common.Sha256Raw([]byte(key)))
	return &digest
}
