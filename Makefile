SHELL := /bin/bash
TIMESTAMP := $(shell date +"%Y%m%d-%H%M")

MAKEFILE_PATH := $(abspath $(lastword $(MAKEFILE_LIST)))
MYROOT := $(dir $(MAKEFILE_PATH))

SRCROOT := $(abspath $(MYROOT)/putget/)

BUILD_PATH := $(abspath $(MYROOT)/_build/)
BUILD_TARGETS := putget keygen purger

GOPATH := $(abspath $(MYROOT)/_go)
GO_BUILD_CGO_ENABLED := 0
GO_BUILD_OPTS := -trimpath -ldflags "-s -w"
GO_BUILD_OPTS_DEV :=

DOCKER ?= docker
DEPLOY_DOCKER ?= podman
MENAME ?= putget
REGISTRY ?= qwasa.net/putget

DEPLOY_USER := putget
DEPLOY_USER_KEY := ./_keys/id_putget
DEPLOY_USER_KEY_PUB := ./_keys/id_putget.pub
DEPLOY_PATH := /home/$(DEPLOY_USER)
DEPLOY_HOST := putget.local
DEPLOY_TARGET := $(DEPLOY_USER)@$(DEPLOY_HOST)
SSH := ssh -i $(DEPLOY_USER_KEY)
SCP := scp -i $(DEPLOY_USER_KEY)
RSYNC := rsync -e "ssh -i $(DEPLOY_USER_KEY)"


#
.PHONY: help

help:
	-@grep -E "^[a-z_0-9\-]+:" "$(strip $(MAKEFILE_LIST))" | grep '##' | sed 's/:.*##/## —/ig' | column -t -s '##'
	-@echo
	-@echo ' ---'
	-@echo ' make tea'
	-@echo ' ---'
	-@echo ' make deploy-sudo-install DEPLOY_TARGET=root@putget.local # root access required'
	-@echo ' make docker-build-image deploy-image deploy-files deploy-create-container'
	-@echo ' make deploy-install-service deploy-restart-service'
	-@echo

#
tea: build start ## build and start
instant_coffee: build_dev start # build fast and start

build: goget ## build
	mkdir -p "$(BUILD_PATH)"
	for target in $(BUILD_TARGETS); do \
		GOPATH="$(GOPATH)" CGO_ENABLED=$(GO_BUILD_CGO_ENABLED) \
		go build \
		-C "$(SRCROOT)" \
		$(GO_BUILD_OPTS) \
		-o "$(BUILD_PATH)/$${target}" \
		"./cmd/$${target}" || exit 1; \
		ls -lh "$(BUILD_PATH)/$${target}"; \
	done

build_dev: GO_BUILD_OPTS = $(GO_BUILD_OPTS_DEV) ## fast build
build_dev: build

goget: ## get dependencies
	mkdir -vp "$(GOPATH)"
	cd "$(SRCROOT)" && GOPATH="$(GOPATH)" go mod vendor -v

clean: ## clean up
	-for target in $(BUILD_TARGETS); do rm -fv "$(BUILD_PATH)/$${target}"; done
	-chmod 700 -R "$(SRCROOT)"/vendor "$(MYROOT)"/vendor "$(MYROOT)"/_go
	-rm -fvr "$(SRCROOT)"/vendor "$(MYROOT)"/vendor "$(MYROOT)"/_go

lint: ## lint in doker with golangci/golangci-lint
	docker run --rm -v ./putget:/app:ro -w /app \
	golangci/golangci-lint golangci-lint run --max-same-issues 0 \
	-E "modernize,govet,staticcheck,errcheck,ineffassign,gocritic,revive,unparam,gocyclo,nakedret,prealloc" \
	/app/... \
	| tee _linter.log

uml: ## make some art
	goplantuml -recursive -hide-private-members -show-implementations -show-aggregations -output "$(MYROOT)/misc/putget.uml" putget
	sed -i '1s/@startuml/@startuml\n!pragma layout smetana\n!theme mars\nscale max 8192 height\nscale max 4096 width\nleft to right direction/' "$(MYROOT)/misc/putget.uml"
	sed -i "s/\s\+color=[a-z']\+//ig; s/Aquamarine/Orange/ig" "$(MYROOT)/misc/putget.uml"
	docker run -u 0:0 --rm -v "$(MYROOT)":/tmp/ -w /tmp plantuml/plantuml --check-before-run --format png /tmp/misc/putget.uml

start: ## local start
	"$(MYROOT)/_build/$(MENAME)"

tests: ## tests (NotImplementedYet)
	@echo "I will add some tests maybe later (most likely never)"

tests-api-requests: TEST_API_PATH ?= http://localhost:8800/
tests-api-requests: TEST_BUCKET ?= test-bucket
tests-api-requests: TEST_BUCKET2 ?= test-bucket2
tests-api-requests: TEST_PUT_N ?= 8
tests-api-requests: TEST_PUT_SLEEP ?= 0.33
tests-api-requests: TEST_XSSEC := \#$(shell head -c 32 /dev/urandom | base32 -w0 | head -c 12 )
tests-api-requests: TEST_PUT_HEADER := $(shell test -x _build/keygen && _build/keygen -method PUT -auth-header)
tests-api-requests: TEST_GET_HEADER := $(shell test -x _build/keygen && _build/keygen -method GET -auth-header)
tests-api-requests: ## test running API

	@echo "TEST_PUT_HEADER=$(TEST_PUT_HEADER)"
	@echo "TEST_GET_HEADER=$(TEST_GET_HEADER)"
	@echo "TEST_XSSEC=$(TEST_XSSEC)"
	@echo "PUTGET_CONFIG_JSON=$${PUTGET_CONFIG_JSON}"
	@echo

	@echo "PUT [→$(TEST_BUCKET) ×$(TEST_PUT_N)] ======"
	@TMP_FILE=$$(mktemp /tmp/putget_test_XXXXXX.bin); \
	head -c 1024 /dev/urandom > "$${TMP_FILE}"; \
	ls -l "$${TMP_FILE}"; \
	md5sum "$$TMP_FILE"; \
	trap 'rm -f "$$TMP_FILE"' EXIT; \
	for i in $$(seq 1 $(TEST_PUT_N)); do \
		curl \
			-X PUT \
			--silent \
			-H "Content-Type: application/octet-stream" \
			-H "X-SSE-C: $(TEST_XSSEC)" \
			-H "$(TEST_PUT_HEADER)" \
			--data-binary "@$${TMP_FILE}" \
			"$(TEST_API_PATH)$(TEST_BUCKET)"; \
		sleep $(TEST_PUT_SLEEP); \
	done;
	@echo

	@echo "PUT [bad accesskey -- expect NOT 200 when 'TEST_PUT_HEADER' is set] ======"
	@curl \
		-X PUT \
		--dump-header -\
		-H "Content-Type: application/octet-stream" \
		-H "X-SSE-C: no-csecret" \
		-H "x-putget-accesskey: no-access" \
		--data "some-data" \
		"$(TEST_API_PATH)$(TEST_BUCKET2)" 2>&1 || true
	@echo

	@echo "GET [/ = buckets list] ======"
	@curl \
		--silent \
		-H "$(TEST_GET_HEADER)" \
		"$(TEST_API_PATH)"
	@echo
	@echo

	@echo "GET [$(TEST_BUCKET)→] ======"
	@TMP_FILE=$$(mktemp /tmp/putget_test_XXXXXX.bin); \
	trap 'rm -f "$$TMP_FILE"' EXIT; \
	curl \
		-X GET \
		--silent \
		--dump-header -\
		-H "$(TEST_GET_HEADER)" \
		-H "X-SSE-C: $(TEST_XSSEC)" \
		-o "$$TMP_FILE" \
		"$(TEST_API_PATH)$(TEST_BUCKET)"; \
	ls -l "$$TMP_FILE"; \
	md5sum "$$TMP_FILE"
	@echo

#
docker-build-image: goget ## build image
	DOCKER_BUILDKIT=1 BUILDKIT_PROGRESS=plain \
	$(DOCKER) build --force-rm --tag "$(REGISTRY)" --file "$(SRCROOT)/Dockerfile" "$(SRCROOT)"

docker-run-container: EXTRAE :=
docker-run-container: ## run container locally
	$(DOCKER) run --rm --name "$(MENAME)" --publish 127.0.0.1:18801:18801 $(EXTRAE) "$(REGISTRY)"

#
create_keys: HT_USER := $(shell openssl rand 12 | base32 -w0 | tr -dc "A-Z0-9")
create_keys: HT_PASSWD := $(shell openssl rand 12 | base32 -w0 | tr -dc "A-Z0-9")
create_keys: HT_PASSWD_HASH := $(shell openssl passwd -6 '$(HT_PASSWD)')
create_keys:
	mkdir -pv ./_keys
	[ -f $(DEPLOY_USER_KEY) ] || \
	ssh-keygen -f $(DEPLOY_USER_KEY) -C "putget"
	[ -f ./_keys/htpasswd ] || \
	(echo '$(HT_USER):$(HT_PASSWD_HASH)' | tee ./_keys/htpasswd && \
	echo '$(HT_USER):$(HT_PASSWD)' | tee ./_keys/htpasswd.txt)

#
deploy-image: ## load container (@deploy host)
	$(DOCKER) save "$(REGISTRY)" | $(SSH) $(DEPLOY_TARGET) $(DEPLOY_DOCKER) load

deploy-create-container: PUBLISH_PORT := 127.0.0.1:18801:18801
deploy-create-container: deploy-stop-container ## create container from loaded/pulled image (@deploy host)
	$(SSH) $(DEPLOY_TARGET) '$(DEPLOY_DOCKER) create \
	--name "$(MENAME)" \
	--network=slirp4netns \
	--publish $(PUBLISH_PORT) \
	--volume "$(DEPLOY_PATH)/files":/files \
	--env-file "$(DEPLOY_PATH)/putget.env" \
	"$(REGISTRY)"'

deploy-stop-container:
	-@$(SSH) $(DEPLOY_TARGET) '$(DEPLOY_DOCKER) container stop -t 1 $(MENAME); $(DEPLOY_DOCKER) container rm $(MENAME)'

deploy-files: ## copy files (to deploy host)
	-$(SSH) $(DEPLOY_TARGET) \
	'whoami; mkdir -vp "$(DEPLOY_PATH)" "$(DEPLOY_PATH)/files" "$(DEPLOY_PATH)/logs"; touch "$(DEPLOY_PATH)/putget.env"'
	-$(RSYNC) -r -v -a --no-o --no-g --chmod=D711,F644 \
	./deploy ./misc/www $(wildcard ./_keys/$(DEPLOY_TARGET)/*) \
	"$(DEPLOY_TARGET):$(DEPLOY_PATH)"

deploy-sudo-install: create_keys ## create service user (@deploy host)
	$(SSH) -t $(DEPLOY_TARGET) sudo "\
	bash /usr/local/sbin/project-user-baker.bash \
	create \
	--nginx --gglauth --linger \
	--authorized='$(shell cat $(DEPLOY_USER_KEY_PUB))' \
	$(DEPLOY_USER)"

deploy-install-service: ## setup nginx proxy and systemd service (@deploy host)
	$(SSH) $(DEPLOY_TARGET) "\
	systemctl --user link --force $(DEPLOY_PATH)/deploy/systemd-podman-putget.service; \
	systemctl --user link --force $(DEPLOY_PATH)/deploy/systemd-putget-maintenance.service; \
	systemctl --user link --force $(DEPLOY_PATH)/deploy/systemd-putget-maintenance.timer; \
	systemctl --user daemon-reload; \
	systemctl --user enable systemd-podman-putget.service; \
	systemctl --user enable systemd-putget-maintenance.timer; \
	"

deploy-uninstall-service: ## remove systemd units (@deploy host)
	$(SSH) $(DEPLOY_TARGET) "\
	systemctl --user disable --now systemd-putget-maintenance.timer; \
	systemctl --user disable --now systemd-podman-putget.service; \
	systemctl --user disable systemd-putget-maintenance.service; \
	rm -fv $(DEPLOY_PATH)/.config/systemd/user/systemd-podman-putget.service \
	$(DEPLOY_PATH)/.config/systemd/user/systemd-putget-maintenance.service \
	$(DEPLOY_PATH)/.config/systemd/user/systemd-putget-maintenance.timer; \
	systemctl --user daemon-reload; \
	"

deploy-stop-service:
	$(SSH) $(DEPLOY_TARGET) "\
	systemctl --user stop systemd-podman-putget.service; \
	"

deploy-restart-service: deploy-stop-service ## (re)start service (@deploy host)
	sleep 2
	$(SSH) $(DEPLOY_TARGET) "\
	systemctl --user daemon-reload; \
	systemctl --user start systemd-podman-putget.service; \
	systemctl --user status systemd-podman-putget.service; \
	(sg www-data -c 'sudo systemctl restart nginx')</dev/null; \
	"
