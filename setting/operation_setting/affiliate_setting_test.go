package operation_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Only a listed inviter manages its invitees' wallets; a user nobody invited
// (inviter 0) never does, whatever the list holds.
func TestManagesWalletOfMatchesListedInvitersOnly(t *testing.T) {
	s := AffiliateSetting{ManagedWalletInviters: "6077\n12, 345"}
	assert.True(t, s.ManagesWalletOf(6077))
	assert.True(t, s.ManagesWalletOf(12))
	assert.True(t, s.ManagesWalletOf(345))
	assert.False(t, s.ManagesWalletOf(607))
	assert.False(t, s.ManagesWalletOf(0))
	empty := AffiliateSetting{}
	assert.False(t, empty.ManagesWalletOf(6077))
}

func TestValidateManagedWalletInviters(t *testing.T) {
	assert.NoError(t, ValidateAffiliateOption("managed_wallet_inviters", ""))
	assert.NoError(t, ValidateAffiliateOption("managed_wallet_inviters", "6077\n12,345"))
	assert.Error(t, ValidateAffiliateOption("managed_wallet_inviters", "gxyunhero@qq.com"))
	assert.Error(t, ValidateAffiliateOption("managed_wallet_inviters", "6077\n0"))
	assert.Error(t, ValidateAffiliateOption("managed_wallet_inviters", "-5"))
}
