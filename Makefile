.PHONY: dev stop test integration gen lint fmt agent build check security test-backend test-web lint-backend lint-web build-backend build-web security-backend security-web
dev stop test integration gen lint fmt agent build check security test-backend test-web lint-backend lint-web build-backend build-web security-backend security-web:
	python scripts/tasks.py $@
