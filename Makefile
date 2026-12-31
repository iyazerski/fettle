VERSION ?= $(shell tr -d '[:space:]' < VERSION)
APPS ?= /Applications
BUILD_DIR = build
NATIVE_LIB = $(BUILD_DIR)/libfettle_native.dylib
DEV_LOG = $(CURDIR)/$(BUILD_DIR)/fettle-dev.log
LDFLAGS_BASE = -X github.com/iyazerski/fettle/internal/appinfo.Version=$(VERSION)

.PHONY: native test dev install clean

native: $(NATIVE_LIB)

$(NATIVE_LIB): $(wildcard swift/*.swift) scripts/build-native.sh scripts/tinyasr.sh internal/dictation/revision
	scripts/build-native.sh $(NATIVE_LIB)

test: $(NATIVE_LIB)
	CGO_ENABLED=0 go test -tags mygo_nowebview ./...
	go test -tags mygo_nowebview -race ./...

# Build Fettle.app and put it in $(APPS), replacing a running copy. Without
# FETTLE_SIGN_IDENTITY it's signed ad hoc, and macOS asks for Accessibility again.
install: $(NATIVE_LIB)
	CGO_ENABLED=0 go build -tags mygo_nowebview -ldflags "-s -w $(LDFLAGS_BASE)" -o $(BUILD_DIR)/fettle ./cmd/fettle
	scripts/bundle.sh $(BUILD_DIR)/fettle $(NATIVE_LIB) $(VERSION) $(BUILD_DIR)
	-pkill -x fettle
	rm -rf $(APPS)/Fettle.app
	cp -R $(BUILD_DIR)/Fettle.app $(APPS)/Fettle.app
	open $(APPS)/Fettle.app

# Build Fettle Dev.app and (re)start it beside the installed Fettle, with its own
# settings, sign-in and shortcut (⌃⌥⇧E). It's signed with a local self-signed
# identity, so macOS keeps its Accessibility grant across builds.
dev: $(NATIVE_LIB)
	CGO_ENABLED=0 go build -tags dev,mygo_nowebview -ldflags "$(LDFLAGS_BASE)" -o $(BUILD_DIR)/fettle-dev ./cmd/fettle
	keychain="$$(scripts/dev-identity.sh)" && \
		FETTLE_DEV=1 FETTLE_SIGN_IDENTITY="Fettle Dev" FETTLE_SIGN_KEYCHAIN="$$keychain" \
		scripts/bundle.sh $(BUILD_DIR)/fettle-dev $(NATIVE_LIB) $(VERSION) $(BUILD_DIR)
	-pkill -x fettle-dev
	for _ in $$(seq 50); do pgrep -qx fettle-dev || break; sleep 0.1; done
	open --stdout "$(DEV_LOG)" --stderr "$(DEV_LOG)" "$(BUILD_DIR)/Fettle Dev.app"

clean:
	rm -rf $(BUILD_DIR)
