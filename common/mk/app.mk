# Common app targets. Each apps/<app>/Makefile sets APP and includes this file.
# Repo-wide checks live in the root Makefile; these targets scope the work to one app.
APP ?= $(notdir $(CURDIR))
ROOT := $(abspath $(CURDIR)/../..)
HAS_API := $(wildcard $(CURDIR)/api)
HAS_WEB := $(wildcard $(CURDIR)/web)
APP_DIRS := $(if $(HAS_API),apps/$(APP)/api)

.PHONY: lint lint/api lint/web test test/api test/web image

ifneq ($(HAS_API),)
lint/api:
	$(MAKE) -C $(ROOT) tools/lint
	cd $(ROOT) && golangci-lint run $(addprefix ./,$(addsuffix /...,$(APP_DIRS)))
	$(MAKE) -C $(ROOT) lint/golines GO_DIRS="$(APP_DIRS)"
	$(MAKE) -C $(ROOT) lint/sql GO_DIRS="$(APP_DIRS)"
	$(MAKE) -C $(ROOT) tools/lint/sqlc
	@if [ -e "$(ROOT)/apps/$(APP)/api/sqlc.yaml" ]; then \
		cd $(ROOT) && sqlc diff -f apps/$(APP)/api/sqlc.yaml; \
	fi
	cd $(ROOT) && ./scripts/lint/check_migration_versions.sh $(APP)
test/api:
	$(MAKE) -C $(ROOT) test/cov/apps APPS=$(APP)
else
lint/api test/api:
	@true
endif

ifneq ($(HAS_WEB),)
lint/web:
	cd $(ROOT) && ./scripts/dev/web_apps.sh lint $(APP)
test/web:
	cd $(ROOT) && ./scripts/dev/web_apps.sh test $(APP)
else
lint/web test/web:
	@true
endif

lint: lint/api lint/web
test: test/api test/web

image:
	cd $(ROOT) && docker build -f common/web/server/Dockerfile --target app --build-arg APP=$(APP) -t ci-local-$(APP) .
	cd $(ROOT) && scripts/images/check_app_starts.sh ci-local-$(APP) $(APP)
