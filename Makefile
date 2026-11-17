.PHONY: check check-backend check-frontend

check: check-backend check-frontend

check-backend:
	go version
	$(MAKE) -C backend test lint build

check-frontend:
	node --version
	npm --version
	npm --prefix frontend ci
	npm --prefix frontend test
	npm --prefix frontend run lint
	npm --prefix frontend run build
