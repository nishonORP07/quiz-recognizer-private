# Makefile for Quiz Recognizer (Server & Windows Client)

SERVER_HOST = 193.182.128.202
SERVER_USER = admin
SERVER_PASS = G7fW6HkCDZD8
REMOTE_DIR = /opt/quiz-recognizer
LOCAL_BIN = bin/quiz-recognizer.exe

.PHONY: all build-client deploy-server test clean

all: build-client

build-client:
	@mkdir -p bin
	@echo "Uploading client source to remote build host..."
	sshpass -p '$(SERVER_PASS)' ssh -o StrictHostKeyChecking=no $(SERVER_USER)@$(SERVER_HOST) 'mkdir -p /tmp/build-quiz-client'
	sshpass -p '$(SERVER_PASS)' scp -o StrictHostKeyChecking=no client/main.go client/go.mod $(SERVER_USER)@$(SERVER_HOST):/tmp/build-quiz-client/
	@echo "Cross-compiling for Windows AMD64 on remote host..."
	sshpass -p '$(SERVER_PASS)' ssh -o StrictHostKeyChecking=no $(SERVER_USER)@$(SERVER_HOST) 'cd /tmp/build-quiz-client && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H windowsgui -s -w" -o quiz-recognizer.exe main.go'
	@echo "Downloading compiled EXE..."
	sshpass -p '$(SERVER_PASS)' scp -o StrictHostKeyChecking=no $(SERVER_USER)@$(SERVER_HOST):/tmp/build-quiz-client/quiz-recognizer.exe $(LOCAL_BIN)
	@echo "Build successful: $(LOCAL_BIN)"

deploy-server:
	@echo "Deploying server..."
	sshpass -p '$(SERVER_PASS)' scp -o StrictHostKeyChecking=no server/main.py server/requirements.txt $(SERVER_USER)@$(SERVER_HOST):$(REMOTE_DIR)/
	sshpass -p '$(SERVER_PASS)' ssh -o StrictHostKeyChecking=no $(SERVER_USER)@$(SERVER_HOST) 'cd $(REMOTE_DIR) && ./venv/bin/pip install -r requirements.txt && echo $(SERVER_PASS) | sudo -S systemctl restart quiz-recognizer.service'
	@echo "Server deployed and restarted."

test:
	@echo "Testing API health..."
	curl -s https://193.182.128.202.sslip.io/quiz-recognizer/api/health
	@echo "\nTesting question recognition..."
	curl -s -X POST https://193.182.128.202.sslip.io/quiz-recognizer/api/recognize -F "file=@/tmp/test_q.jpg"

clean:
	rm -rf bin /tmp/test_q.jpg
