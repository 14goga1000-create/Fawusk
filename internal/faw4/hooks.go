package faw4

import "context"

// Hooks are root-provided services injected by faw4_bridge.go. Nil fields
// keep the standalone defaults so package tests run without the root package.
type Hooks struct {
	Settings                func() Settings
	EmitWorkProgress        func(ctx context.Context, phase string, done, total int64)
	BeforeArchivePublish    func(ctx context.Context, path string) error
	SelectedName            func(ctx context.Context) string
	AVContextActive         func(ctx context.Context) bool
	EntryFactoryActive      func(ctx context.Context) bool
	ValidateEditionMetadata func(entries []Entry) error
	NewExtractionSink       func(ctx context.Context, dest string) (Sink, error)
}

var (
	emitWorkProgressFn        = func(ctx context.Context, phase string, done, total int64) {}
	beforeArchivePublishFn    = func(ctx context.Context, path string) error { return check(ctx) }
	selectedNameFn            = func(ctx context.Context) string { return "" }
	avContextActiveFn         = func(ctx context.Context) bool { return false }
	entryFactoryActiveFn      = func(ctx context.Context) bool { return false }
	validateEditionMetadataFn = func(entries []Entry) error { return nil }
	newExtractionSinkFn       = func(ctx context.Context, dest string) (Sink, error) { return newDefaultSink(ctx, dest) }
)

// SetHooks installs root services; nil fields leave the existing defaults.
func SetHooks(h Hooks) {
	if h.Settings != nil {
		settingsProvider = h.Settings
	}
	if h.EmitWorkProgress != nil {
		emitWorkProgressFn = h.EmitWorkProgress
	}
	if h.BeforeArchivePublish != nil {
		beforeArchivePublishFn = h.BeforeArchivePublish
	}
	if h.SelectedName != nil {
		selectedNameFn = h.SelectedName
	}
	if h.AVContextActive != nil {
		avContextActiveFn = h.AVContextActive
	}
	if h.EntryFactoryActive != nil {
		entryFactoryActiveFn = h.EntryFactoryActive
	}
	if h.ValidateEditionMetadata != nil {
		validateEditionMetadataFn = h.ValidateEditionMetadata
	}
	if h.NewExtractionSink != nil {
		newExtractionSinkFn = h.NewExtractionSink
	}
}

func beforeArchivePublish(ctx context.Context, path string) error {
	return beforeArchivePublishFn(ctx, path)
}

func selectedName(ctx context.Context) string { return selectedNameFn(ctx) }

func avContextActive(ctx context.Context) bool { return avContextActiveFn(ctx) }

func entryFactoryActive(ctx context.Context) bool { return entryFactoryActiveFn(ctx) }

func validateEditionMetadata(entries []Entry) error {
	return validateEditionMetadataFn(entries)
}

func newExtractionSink(ctx context.Context, dest string) (extractionSink, error) {
	return newExtractionSinkFn(ctx, dest)
}
