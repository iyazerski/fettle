package ui

import (
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
)

func onDeviceStatusMsg(t *i18n.Strings, avail llm.Availability) string {
	switch avail {
	case llm.AvailabilityReady:
		return t.OnDeviceReady
	case llm.AvailabilityOldMacOS:
		return t.OnDeviceOldMacOS
	case llm.AvailabilityNotEligible:
		return t.OnDeviceNotEligible
	case llm.AvailabilityTurnedOff:
		return t.OnDeviceTurnedOff
	case llm.AvailabilityNotReady:
		return t.OnDeviceNotReady
	default:
		return t.OnDeviceNotReady
	}
}

func missingMsg(t *i18n.Strings, miss llm.Missing) string {
	switch miss.Kind {
	case llm.MissingOnDevice:
		return onDeviceStatusMsg(t, miss.Availability)
	case llm.MissingSignIn:
		return t.MissingSignIn
	case llm.MissingAPIURL:
		return t.MissingAPIURL
	case llm.MissingModel:
		return t.MissingModel
	default:
		return t.MissingModel
	}
}

func refusalMsg(t *i18n.Strings, kind llm.RefusalKind) string {
	switch kind {
	case llm.RefusalTooLong:
		return t.TooLong
	case llm.RefusalLanguage:
		return t.UnsupportedLanguage
	default:
		return t.Declined
	}
}
