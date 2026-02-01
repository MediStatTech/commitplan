VERSION=v1.0.2

release:
	echo "Only create it after you push the changes to the repository # master"
	git add .; git commit -m "Release $(VERSION)"; git push origin master; git tag $(VERSION); git push origin $(VERSION);

deps:
	# Update all dependencies to their latest versions
	GOPRIVATE=github.com/MediDrive-Tech/* go get -u ./... && go mod tidy

test:
	go test ./...

.PHONY: check-no-reflect
check-no-reflect:
	@echo "Checking for reflect usage in non-test code..."
	@! rg -n "\\breflect\\b" --glob '!**/*_test.go' || (echo "Error: reflect usage found in library code" && exit 1)
