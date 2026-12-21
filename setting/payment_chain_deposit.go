package setting

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// CoreCode addition: top-ups through a per-user on-chain deposit address.

// ChainDepositEnabled offers the wallet method and issues new addresses.
// Turning it off leaves crediting running, because addresses already issued
// keep receiving.
var ChainDepositEnabled = false

// ChainDepositAdminOnly shows the method to administrators only and refuses
// anyone else's address request, so it can be tried before customers see it.
var ChainDepositAdminOnly = true

// ChainDepositBonusRate is the bonus every on-chain deposit earns on top of
// its top-up tier, as a fraction of what it buys: 0.01 is one percent more.
// Taking a deposit on chain costs less than any payment provider's fee.
var ChainDepositBonusRate = 0.01

// ValidateChainDepositBonusRate accepts a fraction from 0 to 1.
func ValidateChainDepositBonusRate(value string) error {
	rate, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(rate) || rate < 0 || rate > 1 {
		return fmt.Errorf("ChainDepositBonusRate must be a fraction from 0 to 1, such as 0.01")
	}
	return nil
}

// ChainDepositTronEnabled credits USDT on TRON (6 decimals) when the deposit
// service reports it, and shows the service's TRON network to customers. False,
// the default, refuses TRON totals and hides the network.
var ChainDepositTronEnabled = false

// ChainDepositNotifyRoot also sends every credit notice and alert to the root
// user's notification channel. Feishu still gets them while its webhook is
// set. False, the default, sends them to Feishu only.
var ChainDepositNotifyRoot = false

// ChainDepositApiUrl is the deposit service's base URL, such as
// "http://10.240.13.4:8081".
var ChainDepositApiUrl = ""

// ChainDepositHmacSecret signs every request to the deposit service and
// verifies every response. It is never returned to the console.
var ChainDepositHmacSecret = ""

// ChainDepositAmountOptions are preset amounts, in the display currency, for a
// wallet whose only way to add funds is the on-chain deposit: the add-funds
// form then takes an amount in that currency and tells the customer how many
// coins to send. The deposit itself takes any amount. Empty, the default,
// leaves the wallet's form as it is.
var ChainDepositAmountOptions []int

// ChainDepositBonusTiers, when any are set, replace the site's top-up tiers
// for on-chain deposits: a credit worth at least a key, in the display
// currency, earns that key's fraction of its quota on top, plus
// ChainDepositBonusRate. The highest key at or below the credit applies, and
// each credit is read on its own. Empty, the default, keeps the site's tiers.
var ChainDepositBonusTiers map[int]float64

// ParseChainDepositAmountOptions reads a ChainDepositAmountOptions value: a
// JSON array of positive whole amounts. No presets is "[]".
func ParseChainDepositAmountOptions(value string) ([]int, error) {
	var options []int
	if err := common.UnmarshalJsonStr(value, &options); err != nil {
		return nil, fmt.Errorf("Deposit amount options must be a JSON array of whole amounts")
	}
	for _, amount := range options {
		if amount <= 0 {
			return nil, fmt.Errorf("Deposit amount %d must be positive", amount)
		}
	}
	return options, nil
}

// ParseChainDepositBonusTiers reads a ChainDepositBonusTiers value: a JSON
// object of positive whole amounts to a fraction above 0 and at most 1. No
// tiers is "{}".
func ParseChainDepositBonusTiers(value string) (map[int]float64, error) {
	var raw map[string]float64
	if err := common.UnmarshalJsonStr(value, &raw); err != nil || raw == nil {
		return nil, fmt.Errorf("Deposit bonus tiers must be a JSON object of amount to fraction")
	}
	tiers := make(map[int]float64, len(raw))
	for key, rate := range raw {
		amount, err := strconv.Atoi(key)
		if err != nil || amount <= 0 {
			return nil, fmt.Errorf("Deposit bonus amount %q must be a positive whole number", key)
		}
		if math.IsNaN(rate) || rate <= 0 || rate > 1 {
			return nil, fmt.Errorf("Deposit bonus for %s must be above 0 and at most 1", key)
		}
		tiers[amount] = rate
	}
	return tiers, nil
}
