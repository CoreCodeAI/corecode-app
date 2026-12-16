package kitutil

import "strings"

// enGroupLead introduces the group in an English no-channel answer, and
// enGroupEnds are the parts that end it in the same sentence.
const enGroupLead = " under group "

var enGroupEnds = []string{" (distributor)", " (retry)", " (request id: ", ": the model is claimed"}

// zhGroupLeads introduce the group in a Chinese no-channel answer;
// zhGroupEnds are where the sentence turns to the model.
var (
	zhGroupLeads = []string{"分组 ", "分組 "}
	zhGroupEnds  = []string{" 下模型 ", " 下对于模型 "}
)

// MaskGroupName removes the group a no-channel answer names, so an answer
// relayed from another gateway does not tell the customer which of that
// gateway's groups could not serve the model. new-api and the gateways built
// on it answer a request none of their channels can take with the group in
// the sentence:
//
//	No available channel for model claude-opus-5-5 under group Claude 真0注入开透传-可蒸馏-特殊 (distributor)
//	分组 Claude 真0注入开透传-可蒸馏-特殊 下模型 claude-opus-5-5 无可用渠道（distributor）
//
// A supplier names its own groups, and a name tells the customer what the
// supplier sells, so the customer sees the sentence without it. A message
// naming no group, or naming one some other way, is returned unchanged.
func MaskGroupName(message string) string {
	if at := strings.Index(message, enGroupLead); at >= 0 {
		start := at + len(enGroupLead)
		end := len(message)
		for _, tail := range enGroupEnds {
			if offset := strings.Index(message[start:], tail); offset >= 0 && start+offset < end {
				end = start + offset
			}
		}
		return message[:at] + message[end:]
	}
	for _, lead := range zhGroupLeads {
		at := strings.Index(message, lead)
		if at < 0 {
			continue
		}
		start := at + len(lead)
		for _, tail := range zhGroupEnds {
			offset := strings.Index(message[start:], tail)
			if offset < 0 {
				continue
			}
			// Drop the group and the "下" that introduced the model.
			return message[:at] + message[start+offset+len(" 下"):]
		}
	}
	return message
}
