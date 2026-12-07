package llm

import "context"

type Availability int32

const (
	AvailabilityReady       Availability = 0
	AvailabilityOldMacOS    Availability = 1
	AvailabilityNotEligible Availability = 2
	AvailabilityTurnedOff   Availability = 3
	AvailabilityNotReady    Availability = 4
)

type RefusalKind uint8

const (
	RefusalTooLong RefusalKind = iota + 1
	RefusalLanguage
	RefusalDeclined
)

type RefusalError struct {
	Kind RefusalKind
}

func (e RefusalError) Error() string {
	switch e.Kind {
	case RefusalTooLong:
		return "the text is too long for the on-device model"
	case RefusalLanguage:
		return "the on-device model doesn't support this language"
	default:
		return "the on-device model declined the text"
	}
}

// OnDeviceDriver bridges to macOS 26 FoundationModels (implemented by internal/native).
type OnDeviceDriver interface {
	Availability() Availability
	Stream(ctx context.Context, instructions, prompt string, onDelta func(string)) error
}
